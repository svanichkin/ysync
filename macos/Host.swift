import AppKit
import FinderSync

let app = NSApplication.shared
app.setActivationPolicy(.regular)
app.activate(ignoringOtherApps: true)
let panel = NSAlert()
panel.messageText = FIFinderSyncController.isExtensionEnabled ? "Расширение Finder включено" : "Значки ysync в Finder"
panel.informativeText = "Разрешите Ysync Finder в расширениях Finder. В терминальном меню ysync включите «Значки Finder» и запустите демон. Зелёный значок означает, что хотя бы один другой узел подтвердил копию, оранжевый — подтверждения нет, красный — конфликт."
panel.addButton(withTitle: "Настройки расширений")
panel.addButton(withTitle: "Закрыть")
if panel.runModal() == .alertFirstButtonReturn {
    FIFinderSyncController.showExtensionManagementInterface()
}
