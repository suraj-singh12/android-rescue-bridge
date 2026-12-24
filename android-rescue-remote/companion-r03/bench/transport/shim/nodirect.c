// nodirect.so: LD_PRELOAD shim that silently drops UDP datagrams sent to
// denied destinations (ARR_DENY_DST="127.0.0.1:41002,..."), as if the
// network lost them. Used only for the iroh candidate: iroh 1.7.0 always runs
// QUIC NAT traversal (QNT) and advertises its bound 127.0.0.1:<port>, so on
// loopback the client would otherwise holepunch straight to the peer's real
// port and bypass udpem. Across real NATs those host addresses are not
// reachable either, so dropping them models the intended topology.
// Counts are written to ARR_SHIM_STATS (JSON) at exit.
#define _GNU_SOURCE
#include <arpa/inet.h>
#include <dlfcn.h>
#include <netinet/in.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/uio.h>
#include <stdatomic.h>

#define MAXDENY 8
static struct sockaddr_in deny[MAXDENY];
static int ndeny = -1;
static atomic_ulong dropped_pkts, dropped_bytes, passed_pkts;

static ssize_t (*real_sendmsg)(int, const struct msghdr *, int);
static ssize_t (*real_sendto)(int, const void *, size_t, int, const struct sockaddr *, socklen_t);
static int (*real_sendmmsg)(int, struct mmsghdr *, unsigned int, int);

static void init(void) {
    if (ndeny >= 0) return;
    real_sendmsg = dlsym(RTLD_NEXT, "sendmsg");
    real_sendto = dlsym(RTLD_NEXT, "sendto");
    real_sendmmsg = dlsym(RTLD_NEXT, "sendmmsg");
    int n = 0;
    const char *e = getenv("ARR_DENY_DST");
    if (e) {
        char buf[512];
        strncpy(buf, e, sizeof buf - 1);
        buf[sizeof buf - 1] = 0;
        for (char *tok = strtok(buf, ","); tok && n < MAXDENY; tok = strtok(NULL, ",")) {
            char *c = strrchr(tok, ':');
            if (!c) continue;
            *c = 0;
            memset(&deny[n], 0, sizeof deny[n]);
            deny[n].sin_family = AF_INET;
            deny[n].sin_port = htons((unsigned short)atoi(c + 1));
            if (inet_pton(AF_INET, tok, &deny[n].sin_addr) == 1) n++;
        }
    }
    ndeny = n;
}

static int denied(const void *sa, socklen_t len) {
    if (!sa || len < sizeof(struct sockaddr_in)) return 0;
    const struct sockaddr_in *s = sa;
    if (s->sin_family == AF_INET) {
        for (int i = 0; i < ndeny; i++)
            if (s->sin_port == deny[i].sin_port && s->sin_addr.s_addr == deny[i].sin_addr.s_addr) return 1;
    } else if (s->sin_family == AF_INET6 && len >= sizeof(struct sockaddr_in6)) {
        const struct sockaddr_in6 *s6 = sa; // v4-mapped
        if (IN6_IS_ADDR_V4MAPPED(&s6->sin6_addr)) {
            uint32_t a;
            memcpy(&a, &s6->sin6_addr.s6_addr[12], 4);
            for (int i = 0; i < ndeny; i++)
                if (s6->sin6_port == deny[i].sin_port && a == deny[i].sin_addr.s_addr) return 1;
        }
    }
    return 0;
}

static size_t iovlen(const struct msghdr *m) {
    size_t t = 0;
    for (size_t i = 0; i < m->msg_iovlen; i++) t += m->msg_iov[i].iov_len;
    return t;
}

ssize_t sendmsg(int fd, const struct msghdr *m, int flags) {
    init();
    if (denied(m->msg_name, m->msg_namelen)) {
        size_t n = iovlen(m);
        atomic_fetch_add(&dropped_pkts, 1);
        atomic_fetch_add(&dropped_bytes, n);
        return (ssize_t)n;
    }
    atomic_fetch_add(&passed_pkts, 1);
    return real_sendmsg(fd, m, flags);
}

ssize_t sendto(int fd, const void *b, size_t len, int flags, const struct sockaddr *to, socklen_t tl) {
    init();
    if (denied(to, tl)) {
        atomic_fetch_add(&dropped_pkts, 1);
        atomic_fetch_add(&dropped_bytes, len);
        return (ssize_t)len;
    }
    atomic_fetch_add(&passed_pkts, 1);
    return real_sendto(fd, b, len, flags, to, tl);
}

int sendmmsg(int fd, struct mmsghdr *v, unsigned int vlen, int flags) {
    init();
    for (unsigned int i = 0; i < vlen; i++) {
        if (denied(v[i].msg_hdr.msg_name, v[i].msg_hdr.msg_namelen)) {
            // slow path: send one by one
            for (unsigned int j = 0; j < vlen; j++) {
                ssize_t r = sendmsg(fd, &v[j].msg_hdr, flags);
                if (r < 0) return j > 0 ? (int)j : -1;
                v[j].msg_len = (unsigned int)r;
            }
            return (int)vlen;
        }
    }
    atomic_fetch_add(&passed_pkts, vlen);
    return real_sendmmsg(fd, v, vlen, flags);
}

__attribute__((destructor)) static void fini(void) {
    const char *p = getenv("ARR_SHIM_STATS");
    if (!p) return;
    FILE *f = fopen(p, "w");
    if (!f) return;
    fprintf(f, "{\"deny\":\"%s\",\"dropped_pkts\":%lu,\"dropped_bytes\":%lu,\"passed_send_calls\":%lu}\n",
            getenv("ARR_DENY_DST") ? getenv("ARR_DENY_DST") : "", atomic_load(&dropped_pkts),
            atomic_load(&dropped_bytes), atomic_load(&passed_pkts));
    fclose(f);
}
