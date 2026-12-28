// Local, non-synchronizing Keychain record. Never pass secrets in arguments.
// Compile once with swiftc. An existing pairing is never silently replaced.
import Foundation
import Security

let query: [String: Any] = [
    kSecClass as String: kSecClassGenericPassword,
    kSecAttrService as String: "com.androidrescue.r06.private",
    kSecAttrAccount as String: "personal-mac",
    kSecAttrSynchronizable as String: false
]
guard CommandLine.arguments.count == 2 else { exit(2) }
switch CommandLine.arguments[1] {
case "add":
    let record = FileHandle.standardInput.readDataToEndOfFile()
    guard !record.isEmpty, record.count <= 2048 else { exit(2) }
    var add = query
    add[kSecValueData as String] = record
    add[kSecAttrAccessible as String] = kSecAttrAccessibleWhenUnlockedThisDeviceOnly
    guard SecItemAdd(add as CFDictionary, nil) == errSecSuccess else { exit(3) }
case "read":
    guard isatty(STDOUT_FILENO) == 0 else { exit(2) }
    var read = query
    read[kSecReturnData as String] = true
    var item: CFTypeRef?
    guard SecItemCopyMatching(read as CFDictionary, &item) == errSecSuccess,
          let data = item as? Data else { exit(3) }
    FileHandle.standardOutput.write(data)
case "remove":
    let result = SecItemDelete(query as CFDictionary)
    guard result == errSecSuccess || result == errSecItemNotFound else { exit(3) }
default:
    exit(2)
}
