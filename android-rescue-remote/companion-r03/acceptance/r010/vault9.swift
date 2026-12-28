// R0.9 macOS Keychain helper for saved copies. One non-synchronising
// generic-password item per repository ("vault" on this Mac, "offmac"),
// readable only while this Mac is unlocked and never migrated to another
// device. Secrets travel only over standard input and output, never in
// arguments. Kept separate from device7.swift so the existing pairing
// items keep their Keychain access and no new prompt appears for them.
// Compile once: xcrun swiftc vault9.swift -o vault9
import Foundation
import Security

let service = "com.androidrescue.r09.saved"

func base(_ account: String) -> [String: Any] {
    return [
        kSecClass as String: kSecClassGenericPassword,
        kSecAttrService as String: service,
        kSecAttrAccount as String: account,
        kSecAttrSynchronizable as String: false,
    ]
}

func validName(_ s: String) -> Bool {
    return !s.isEmpty && s.count <= 32 && s.allSatisfy { "abcdefghijklmnopqrstuvwxyz0123456789-".contains($0) }
}

let args = CommandLine.arguments
guard args.count == 3, validName(args[2]) else { exit(2) }
switch args[1] {
case "get":
    guard isatty(STDOUT_FILENO) == 0 else { exit(2) }
    var q = base(args[2])
    q[kSecReturnData as String] = true
    var item: CFTypeRef?
    let status = SecItemCopyMatching(q as CFDictionary, &item)
    if status == errSecItemNotFound { exit(5) }
    guard status == errSecSuccess, let data = item as? Data else { exit(3) }
    FileHandle.standardOutput.write(data)
case "put":
    let secret = FileHandle.standardInput.readDataToEndOfFile()
    guard !secret.isEmpty, secret.count <= 4096 else { exit(2) }
    let status = SecItemUpdate(base(args[2]) as CFDictionary, [kSecValueData as String: secret] as CFDictionary)
    if status == errSecItemNotFound {
        var add = base(args[2])
        add[kSecValueData as String] = secret
        add[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
        guard SecItemAdd(add as CFDictionary, nil) == errSecSuccess else { exit(3) }
    } else if status != errSecSuccess {
        exit(3)
    }
case "delete":
    // Used only by the kit's self-test item "selftest".
    guard args[2] == "selftest" else { exit(2) }
    let status = SecItemDelete(base(args[2]) as CFDictionary)
    guard status == errSecSuccess || status == errSecItemNotFound else { exit(3) }
default:
    exit(2)
}
