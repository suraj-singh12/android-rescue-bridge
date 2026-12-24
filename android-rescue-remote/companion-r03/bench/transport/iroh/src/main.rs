//! R0.3 transport bench, iroh 1.7.0 candidate (extended copy of the R0.2 bench,
//! original kept as src/main_r02.rs.orig).
//!
//! `phone`  = server + sender: binds a FIXED 127.0.0.1 port, writes its
//!            EndpointAddr to --addr-file, accepts one connection, reads an
//!            8-byte length L from the first bi-stream, streams L bytes of
//!            ChaCha8 (seeded) in 256 KiB writes, then their SHA-256.
//! `desktop`= client + receiver: binds a FIXED port, reads the phone's
//!            EndpointAddr, REPLACES its addresses with the single direct
//!            address --via (the udpem desktop-facing socket F1), dials,
//!            requests --size bytes, reads until done or --cap seconds.
//!
//! RelayMode::Disabled, presets::Minimal (no address lookup). Output: one JSON
//! object (same field names as the Go candidates) to --out.

use std::{
    net::SocketAddr,
    path::PathBuf,
    sync::{Arc, Mutex},
    time::{Duration, Instant, SystemTime, UNIX_EPOCH},
};

use anyhow::{Context, Result, bail};
use iroh::{
    Endpoint, EndpointAddr, RelayMode, SecretKey, TransportAddr,
    endpoint::{Connection, PathEvent, QuicTransportConfig, presets},
};
use rand_chacha::ChaCha8Rng;
use rand_core::{RngCore, SeedableRng};
use serde_json::{Value, json};
use sha2::{Digest, Sha256};

const ALPN: &[u8] = b"arr/r03-bench/1";
const CHUNK: usize = 256 * 1024;
const GAP: Duration = Duration::from_millis(200);

#[derive(Debug, Default, Clone)]
struct Args {
    mode: String,
    addr_file: PathBuf,
    bind: String,
    via: Option<SocketAddr>,
    size: u64,
    cap_s: f64,
    seed: u64,
    key_seed: Option<u8>,
    out: Option<PathBuf>,
    /// QUIC flow-control windows in bytes (0 = iroh/noq defaults:
    /// stream_receive_window 1.25 MB, send_window 10 MB).
    window: u64,
}

fn parse_args() -> Result<Args> {
    let mut a = Args { size: 256 << 20, cap_s: 30.0, seed: 0x5EED_0003, ..Default::default() };
    let mut it = std::env::args().skip(1);
    a.mode = it.next().context(
        "usage: iroh-bench-r03 <phone|desktop> --addr-file F --bind A [--via F1] [--size N] [--cap S] [--seed S] [--out P]",
    )?;
    while let Some(k) = it.next() {
        let mut v = || it.next().with_context(|| format!("missing value for {k}"));
        match k.as_str() {
            "--addr-file" => a.addr_file = v()?.into(),
            "--bind" => a.bind = v()?,
            "--via" => a.via = Some(v()?.parse()?),
            "--size" => a.size = v()?.parse()?,
            "--cap" => a.cap_s = v()?.parse()?,
            "--seed" => a.seed = v()?.parse()?,
            "--key-seed" => a.key_seed = Some(v()?.parse()?),
            "--out" => a.out = Some(v()?.into()),
            "--window" => a.window = v()?.parse()?,
            other => bail!("unknown arg {other}"),
        }
    }
    if a.addr_file.as_os_str().is_empty() || a.bind.is_empty() {
        bail!("--addr-file and --bind are required");
    }
    Ok(a)
}

fn unix_ms() -> f64 {
    SystemTime::now().duration_since(UNIX_EPOCH).unwrap().as_secs_f64() * 1000.0
}

fn vm_hwm_mib() -> f64 {
    std::fs::read_to_string("/proc/self/status")
        .ok()
        .and_then(|s| {
            s.lines()
                .find(|l| l.starts_with("VmHWM:"))?
                .split_whitespace()
                .nth(1)?
                .parse::<f64>()
                .ok()
        })
        .map(|kb| kb / 1024.0)
        .unwrap_or(0.0)
}

/// user+sys CPU of this process in ms (from /proc/self/stat, CLK_TCK=100).
fn cpu_ms() -> f64 {
    let Ok(stat) = std::fs::read_to_string("/proc/self/stat") else { return 0.0 };
    let Some((_, after)) = stat.rsplit_once(')') else { return 0.0 };
    let f: Vec<&str> = after.split_whitespace().collect();
    let ut: f64 = f.get(11).and_then(|x| x.parse().ok()).unwrap_or(0.0);
    let st: f64 = f.get(12).and_then(|x| x.parse().ok()).unwrap_or(0.0);
    (ut + st) * 10.0
}

async fn build_endpoint(a: &Args, is_phone: bool) -> Result<Endpoint> {
    let mut b = Endpoint::builder(presets::Minimal);
    if let Some(k) = a.key_seed {
        b = b.secret_key(SecretKey::from_bytes(&[k; 32]));
    }
    if is_phone {
        b = b.alpns(vec![ALPN.to_vec()]);
    }
    b = b.clear_ip_transports().bind_addr(a.bind.as_str())?;
    b = b.relay_mode(RelayMode::Disabled);
    if a.window > 0 {
        let w = iroh::endpoint::VarInt::from_u64(a.window)?;
        let tc = QuicTransportConfig::builder()
            .stream_receive_window(w)
            .receive_window(w)
            .send_window(a.window)
            .build();
        b = b.transport_config(tc);
    }
    Ok(b.bind().await?)
}

fn paths_json(conn: &Connection) -> Vec<Value> {
    conn.paths()
        .iter()
        .map(|p| {
            json!({
                "remote": format!("{:?}", p.remote_addr()),
                "selected": p.is_selected(),
                "rtt_us": p.rtt().as_micros() as u64,
            })
        })
        .collect()
}

fn spawn_path_event_log(conn: &Connection) -> Arc<Mutex<Vec<Value>>> {
    use n0_future::StreamExt;
    let log = Arc::new(Mutex::new(Vec::new()));
    let mut events = conn.path_events();
    let log2 = log.clone();
    tokio::spawn(async move {
        while let Some(ev) = events.next().await {
            let kind = match &ev {
                PathEvent::Opened { .. } => "opened",
                PathEvent::Closed { .. } => "closed",
                PathEvent::Selected { .. } => "selected",
                _ => "other",
            };
            log2.lock().unwrap().push(json!({"unix_ms": unix_ms(), "kind": kind, "event": format!("{ev:?}")}));
        }
    });
    log
}

type Shared = Arc<Mutex<Value>>;

fn write_result(a: &Args, v: &Value) {
    let s = format!("{v}\n");
    match &a.out {
        Some(p) => {
            let tmp = p.with_extension("tmp");
            let _ = std::fs::write(&tmp, s);
            let _ = std::fs::rename(&tmp, p);
        }
        None => print!("{s}"),
    }
}

/// On SIGTERM/SIGINT: write whatever we have and exit.
fn install_signal(a: Args, res: Shared) {
    tokio::spawn(async move {
        use tokio::signal::unix::{SignalKind, signal};
        let mut t = signal(SignalKind::terminate()).unwrap();
        let mut i = signal(SignalKind::interrupt()).unwrap();
        tokio::select! { _ = t.recv() => {}, _ = i.recv() => {} }
        let mut v = res.lock().unwrap().clone();
        if v.get("error").map(|e| e.is_null()).unwrap_or(true) {
            v["error"] = json!("killed by signal");
            v["error_unix_ms"] = json!(unix_ms());
        }
        if v["cpu_ms_at_end"].as_f64().unwrap_or(0.0) == 0.0 {
            v["cpu_ms_at_end"] = json!(cpu_ms());
        }
        v["vmhwm_mib"] = json!(vm_hwm_mib());
        write_result(&a, &v);
        std::process::exit(0);
    });
}

async fn run_phone(a: Args, res: Shared) -> Result<()> {
    let ep = build_endpoint(&a, true).await?;
    let addr: EndpointAddr = ep.addr();
    let tmp = a.addr_file.with_extension("tmp");
    std::fs::write(&tmp, serde_json::to_vec(&addr)?)?;
    std::fs::rename(&tmp, &a.addr_file)?;
    res.lock().unwrap()["info"]["advertised_addr"] = json!(addr);
    res.lock().unwrap()["info"]["bound_sockets"] = json!(format!("{:?}", ep.bound_sockets()));
    let incoming = ep.accept().await.context("endpoint closed")?;
    let conn = incoming.accept()?.await?;
    let events = spawn_path_event_log(&conn);
    let (mut send, mut recv) = conn.accept_bi().await?;
    let mut req = [0u8; 8];
    recv.read_exact(&mut req).await?;
    let size = u64::from_be_bytes(req);
    {
        let mut r = res.lock().unwrap();
        r["ready_unix_ms"] = json!(unix_ms());
        r["requested_bytes"] = json!(size);
        r["transfer_start_unix_ms"] = json!(unix_ms());
        r["info"]["paths_at_connect"] = json!(paths_json(&conn));
    }
    let mut rng = ChaCha8Rng::seed_from_u64(a.seed);
    let mut hasher = Sha256::new();
    let mut buf = vec![0u8; CHUNK];
    let mut left = size;
    let mut sent: u64 = 0;
    let outcome: Result<()> = async {
        while left > 0 {
            let n = left.min(CHUNK as u64) as usize;
            rng.fill_bytes(&mut buf[..n]);
            hasher.update(&buf[..n]);
            send.write_all(&buf[..n]).await?;
            left -= n as u64;
            sent += n as u64;
            res.lock().unwrap()["bytes"] = json!(sent);
        }
        let digest = hasher.finalize();
        send.write_all(&digest).await?;
        send.finish()?;
        res.lock().unwrap()["transfer_end_unix_ms"] = json!(unix_ms());
        res.lock().unwrap()["complete"] = json!(true);
        // wait for the desktop's ack byte / close
        let mut ack = [0u8; 1];
        let _ = recv.read_exact(&mut ack).await;
        Ok(())
    }
    .await;
    let mut r = res.lock().unwrap();
    if let Err(e) = outcome {
        r["error"] = json!(format!("{e:#}"));
        r["error_unix_ms"] = json!(unix_ms());
    }
    r["cpu_ms_at_end"] = json!(cpu_ms());
    r["info"]["paths_at_end"] = json!(paths_json(&conn));
    r["info"]["path_events"] = json!(events.lock().unwrap().clone());
    r["info"]["conn_stats"] = json!(format!("{:?}", conn.stats()));
    r["vmhwm_mib"] = json!(vm_hwm_mib());
    let v = r.clone();
    drop(r);
    write_result(&a, &v);
    conn.close(0u32.into(), b"done");
    Ok(())
}

async fn run_desktop(a: Args, res: Shared) -> Result<()> {
    let ep = build_endpoint(&a, false).await?;
    // wait for the phone's addr file
    let t_wait = Instant::now();
    let mut addr: EndpointAddr = loop {
        if let Ok(b) = std::fs::read(&a.addr_file) {
            break serde_json::from_slice(&b)?;
        }
        if t_wait.elapsed() > Duration::from_secs(15) {
            bail!("timeout waiting for addr file");
        }
        tokio::time::sleep(Duration::from_millis(2)).await;
    };
    res.lock().unwrap()["info"]["phone_advertised_addr"] = json!(addr);
    if let Some(via) = a.via {
        addr.addrs = [TransportAddr::Ip(via)].into_iter().collect();
    }
    res.lock().unwrap()["info"]["dialed_addr"] = json!(addr);
    let conn = ep.connect(addr, ALPN).await?;
    let events = spawn_path_event_log(&conn);
    let (mut send, mut recv) = conn.open_bi().await?;
    send.write_all(&a.size.to_be_bytes()).await?;
    {
        let mut r = res.lock().unwrap();
        r["ready_unix_ms"] = json!(unix_ms());
        r["transfer_start_unix_ms"] = json!(unix_ms());
        r["requested_bytes"] = json!(a.size);
        r["info"]["paths_at_connect"] = json!(paths_json(&conn));
    }
    let deadline = tokio::time::Instant::now() + Duration::from_secs_f64(a.cap_s);
    let mut hasher = Sha256::new();
    let mut trailer: Vec<u8> = Vec::with_capacity(32);
    let mut buf = vec![0u8; CHUNK];
    let mut got: u64 = 0;
    let total = a.size + 32;
    let mut last: Option<Instant> = None;
    let mut last_unix = 0.0;
    let mut first_unix = 0.0;
    let mut gaps: Vec<Value> = Vec::new();
    let t_start = Instant::now();
    let mut bins: Vec<u64> = Vec::new();
    let mut capped = false;
    let mut err: Option<String> = None;
    while got < total {
        let r = tokio::time::timeout_at(deadline, recv.read(&mut buf)).await;
        let r = match r {
            Err(_) => {
                capped = true;
                break;
            }
            Ok(r) => r,
        };
        match r {
            Ok(Some(n)) => {
                let now = Instant::now();
                let nu = unix_ms();
                match last {
                    None => first_unix = nu,
                    Some(l) if now.duration_since(l) > GAP => {
                        gaps.push(json!({"from_unix_ms": last_unix, "to_unix_ms": nu}))
                    }
                    _ => {}
                }
                last = Some(now);
                last_unix = nu;
                let bi = (now.duration_since(t_start).as_millis() / 100) as usize;
                if bins.len() <= bi {
                    bins.resize(bi + 1, 0);
                }
                bins[bi] += n as u64;
                let mut b = &buf[..n];
                if got < a.size {
                    let k = (n as u64).min(a.size - got) as usize;
                    hasher.update(&b[..k]);
                    b = &b[k..];
                    got += k as u64;
                }
                if !b.is_empty() {
                    trailer.extend_from_slice(b);
                    got += b.len() as u64;
                }
            }
            Ok(None) => {
                err = Some(format!("stream ended early at {got}"));
                break;
            }
            Err(e) => {
                err = Some(format!("{e:#}"));
                break;
            }
        }
    }
    let end_unix = unix_ms();
    let cpu_end = cpu_ms();
    let data = got.min(a.size);
    let complete = got >= total;
    if complete {
        let _ = send.write_all(&[1u8]).await;
        let _ = send.finish();
    }
    let local = hasher.finalize();
    // regenerate the expected prefix (not timed)
    let mut rng = ChaCha8Rng::seed_from_u64(a.seed);
    let mut h2 = Sha256::new();
    let mut left = data;
    while left > 0 {
        let n = left.min(CHUNK as u64) as usize;
        rng.fill_bytes(&mut buf[..n]);
        h2.update(&buf[..n]);
        left -= n as u64;
    }
    let expected = h2.finalize();
    let paths_end = paths_json(&conn);
    {
        let mut r = res.lock().unwrap();
        r["bytes"] = json!(data);
        r["complete"] = json!(complete);
        r["capped"] = json!(capped);
        if complete {
            r["sha_ok"] = json!(trailer.len() >= 32 && trailer[..32] == local[..] && local == expected);
        } else {
            r["prefix_ok"] = json!(local == expected);
        }
        if let Some(e) = &err {
            r["error"] = json!(e);
            r["error_unix_ms"] = json!(end_unix);
        }
        r["gaps"] = json!(gaps);
        r["bins_100ms"] = json!(bins);
        r["first_read_unix_ms"] = json!(first_unix);
        r["last_read_unix_ms"] = json!(last_unix);
        r["transfer_end_unix_ms"] = json!(end_unix);
        r["cpu_ms_at_end"] = json!(cpu_end);
        r["info"]["paths_at_end"] = json!(paths_end);
        r["info"]["path_events"] = json!(events.lock().unwrap().clone());
        r["info"]["conn_stats"] = json!(format!("{:?}", conn.stats()));
        r["info"]["close_reason"] = json!(format!("{:?}", conn.close_reason()));
        r["vmhwm_mib"] = json!(vm_hwm_mib());
    }
    if complete {
        // give the ack a moment to leave before closing
        tokio::time::sleep(Duration::from_millis(50)).await;
    }
    conn.close(0u32.into(), b"done");
    let v = res.lock().unwrap().clone();
    write_result(&a, &v);
    tokio::time::timeout(Duration::from_secs(1), ep.close()).await.ok();
    Ok(())
}

#[tokio::main]
async fn main() -> Result<()> {
    let a = parse_args()?;
    let res: Shared = Arc::new(Mutex::new(json!({
        "role": a.mode, "candidate": "iroh", "bytes": 0, "complete": false, "capped": false,
        "sha_ok": null, "prefix_ok": null, "cpu_ms_at_end": 0.0, "info": {}
    })));
    install_signal(a.clone(), res.clone());
    let r = match a.mode.as_str() {
        "phone" => run_phone(a.clone(), res.clone()).await,
        "desktop" => run_desktop(a.clone(), res.clone()).await,
        m => bail!("unknown mode {m}"),
    };
    if let Err(e) = r {
        let mut v = res.lock().unwrap().clone();
        v["error"] = json!(format!("connect/run: {e:#}"));
        v["error_unix_ms"] = json!(unix_ms());
        v["cpu_ms_at_end"] = json!(cpu_ms());
        v["vmhwm_mib"] = json!(vm_hwm_mib());
        write_result(&a, &v);
    }
    Ok(())
}
