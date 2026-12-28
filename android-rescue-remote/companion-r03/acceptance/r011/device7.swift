// R0.7 macOS Keychain helper for My Devices. One non-synchronising
// generic-password item per paired phone, readable only while this Mac is
// unlocked and never migrated to another device. Secrets travel only over
// standard input and output, never in arguments. An existing pairing is
// never replaced (exit 4). Compile once: xcrun swiftc device7.swift -o device7
import Foundation
import Security

let service = "com.androidrescue.r07.private"

func base(_ account: String?) -> [String: Any] {
    var q: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: service,
        kSecAttrSynchronizable as String: false,
    ]
    if let a = account { q[kSecAttrAccount as String] = a }
    return q
}

func validID(_ s: String) -> Bool {
    return s.count == 12 && s.allSatisfy { "0123456789abcdef".contains($0) }
}

let args = CommandLine.arguments
guard args.count >= 2 else { exit(2) }
switch args[1] {
case "list":
    guard isatty(STDOUT_FILENO) == 0 else { exit(2) }
    var q = base(nil)
    q[kSecMatchLimit as String] = kSecMatchLimitAll
    q[kSecReturnData as String] = true
    var items: CFTypeRef?
    let status = SecItemCopyMatching(q as CFDictionary, &items)
    if status == errSecItemNotFound { FileHandle.standardOutput.write("[]".data(using: .utf8)!); exit(0) }
    guard status == errSecSuccess, let list = items as? [Data] else { exit(3) }
    var out = Data("[".utf8)
    for (i, d) in list.enumerated() {
        if i > 0 { out.append(Data(",".utf8)) }
        out.append(d)
    }
    out.append(Data("]".utf8))
    FileHandle.standardOutput.write(out)
case "add":
    guard args.count == 3, validID(args[2]) else { exit(2) }
    let record = FileHandle.standardInput.readDataToEndOfFile()
    guard !record.isEmpty, record.count <= 16384 else { exit(2) }
    var add = base(args[2])
    add[kSecValueData as String] = record
    add[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    let status = SecItemAdd(add as CFDictionary, nil)
    if status == errSecDuplicateItem { exit(4) }
    guard status == errSecSuccess else { exit(3) }
case "remove":
    guard args.count == 3, validID(args[2]) else { exit(2) }
    let status = SecItemDelete(base(args[2]) as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else { exit(3) }
case "read-r06":
    // Explicit, owner-requested import of the single R0.6 pairing.
    guard isatty(STDOUT_FILENO) == 0 else { exit(2) }
    let q: [String: Any] = [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: "com.androidrescue.r06.private",
        kSecAttrAccount as String: "personal-mac",
        kSecAttrSynchronizable as String: false,
        kSecReturnData as String: true,
    ]
    var item: CFTypeRef?
    guard SecItemCopyMatching(q as CFDictionary, &item) == errSecSuccess, let data = item as? Data else { exit(3) }
    FileHandle.standardOutput.write(data)
default:
    exit(2)
}
