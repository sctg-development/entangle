// Dock launcher for one entangle Claude account. Built by `entangle launch --dock`.
// Click the icon: a menu pops up. Right-click it while running: the same menu in the Dock.
import AppKit

func renderIcon(path: String, text: String, hue: CGFloat) {
    let size: CGFloat = 1024
    let img = NSImage(size: NSSize(width: size, height: size))
    img.lockFocus()
    let c = NSPoint(x: size / 2, y: size / 2)

    // Squircle tinted with the account's colour, so accounts differ in the Dock.
    let rect = NSRect(x: 100, y: 100, width: size - 200, height: size - 200)
    let bg = NSBezierPath(roundedRect: rect, xRadius: 190, yRadius: 190)
    NSGradient(starting: NSColor(calibratedHue: hue, saturation: 0.50, brightness: 0.42, alpha: 1),
               ending: NSColor(calibratedHue: hue, saturation: 0.55, brightness: 0.22, alpha: 1))?
        .draw(in: bg, angle: -90)

    // Centre: a stylised radiating burst in Claude's terracotta.
    NSColor(calibratedRed: 0.851, green: 0.467, blue: 0.341, alpha: 1).setStroke()
    let lengths: [CGFloat] = [170, 120, 160, 125, 170, 115, 165, 120, 170, 118, 158, 125]
    for (i, len) in lengths.enumerated() {
        let a = CGFloat(i) * .pi * 2 / CGFloat(lengths.count) + .pi / 12
        let line = NSBezierPath()
        line.lineWidth = 36
        line.lineCapStyle = .round
        line.move(to: NSPoint(x: c.x + cos(a) * 4, y: c.y + sin(a) * 4))
        line.line(to: NSPoint(x: c.x + cos(a) * len, y: c.y + sin(a) * len))
        line.stroke()
    }

    // Three satellites: Desktop (top), CLI (bottom left), VS Code (bottom right).
    let r: CGFloat = 92, d: CGFloat = 290
    func badge(_ deg: CGFloat, _ fill: NSColor, _ draw: (NSPoint, CGFloat) -> Void) {
        let a = deg * .pi / 180
        let p = NSPoint(x: c.x + cos(a) * d, y: c.y + sin(a) * d)
        let circle = NSBezierPath(ovalIn: NSRect(x: p.x - r, y: p.y - r, width: 2 * r, height: 2 * r))
        fill.setFill()
        circle.fill()
        NSColor(white: 1, alpha: 0.9).setStroke()
        circle.lineWidth = 8
        circle.stroke()
        let g = NSAffineTransform()
        g.translateX(by: p.x, yBy: p.y); g.scale(by: 0.82); g.translateX(by: -p.x, yBy: -p.y)
        g.concat()
        draw(p, r)
        g.invert(); g.concat()
    }
    func stroke(_ path: NSBezierPath, _ color: NSColor, _ w: CGFloat) {
        color.setStroke()
        path.lineWidth = w
        path.lineCapStyle = .round
        path.lineJoinStyle = .round
        path.stroke()
    }
    // Desktop: a monitor on its stand.
    badge(90, NSColor.white) { p, r in
        let dark = NSColor(white: 0.15, alpha: 1)
        stroke(NSBezierPath(roundedRect: NSRect(x: p.x - 56, y: p.y - 24, width: 112, height: 78), xRadius: 10, yRadius: 10), dark, 12)
        let stand = NSBezierPath()
        stand.move(to: NSPoint(x: p.x, y: p.y - 24)); stand.line(to: NSPoint(x: p.x, y: p.y - 46))
        stand.move(to: NSPoint(x: p.x - 28, y: p.y - 48)); stand.line(to: NSPoint(x: p.x + 28, y: p.y - 48))
        stroke(stand, dark, 12)
    }
    // CLI: a prompt, ">_".
    badge(210, NSColor(white: 0.12, alpha: 1)) { p, r in
        let chev = NSBezierPath()
        chev.move(to: NSPoint(x: p.x - 50, y: p.y + 36)); chev.line(to: NSPoint(x: p.x - 8, y: p.y))
        chev.line(to: NSPoint(x: p.x - 50, y: p.y - 36))
        stroke(chev, NSColor(calibratedRed: 0.4, green: 0.9, blue: 0.5, alpha: 1), 15)
        let us = NSBezierPath()
        us.move(to: NSPoint(x: p.x + 8, y: p.y - 38)); us.line(to: NSPoint(x: p.x + 54, y: p.y - 38))
        stroke(us, NSColor.white, 15)
    }
    // VS Code: blue with angle brackets.
    badge(330, NSColor(calibratedRed: 0.0, green: 0.478, blue: 0.8, alpha: 1)) { p, r in
        let l = NSBezierPath()
        l.move(to: NSPoint(x: p.x - 22, y: p.y + 44)); l.line(to: NSPoint(x: p.x - 62, y: p.y))
        l.line(to: NSPoint(x: p.x - 22, y: p.y - 44))
        let rr = NSBezierPath()
        rr.move(to: NSPoint(x: p.x + 22, y: p.y + 44)); rr.line(to: NSPoint(x: p.x + 62, y: p.y))
        rr.line(to: NSPoint(x: p.x + 22, y: p.y - 44))
        let slash = NSBezierPath()
        slash.move(to: NSPoint(x: p.x + 10, y: p.y + 48)); slash.line(to: NSPoint(x: p.x - 10, y: p.y - 48))
        stroke(l, .white, 14); stroke(rr, .white, 14); stroke(slash, .white, 12)
    }

    // Account initial, bottom centre.
    let pill = NSBezierPath(roundedRect: NSRect(x: c.x - 62, y: 140, width: 124, height: 96), xRadius: 48, yRadius: 48)
    NSColor(white: 0, alpha: 0.45).setFill()
    pill.fill()
    let para = NSMutableParagraphStyle()
    para.alignment = .center
    let s = NSAttributedString(string: text, attributes: [
        .font: NSFont.systemFont(ofSize: 70, weight: .bold),
        .foregroundColor: NSColor.white,
        .paragraphStyle: para,
    ])
    s.draw(in: NSRect(x: c.x - 62, y: 188 - s.size().height / 2, width: 124, height: s.size().height))

    img.unlockFocus()
    guard let tiff = img.tiffRepresentation, let rep = NSBitmapImageRep(data: tiff),
          let png = rep.representation(using: .png, properties: [:]) else { exit(1) }
    try? png.write(to: URL(fileURLWithPath: path))
}

let argv = CommandLine.arguments
if argv.count >= 5 && argv[1] == "--render-icon" {
    renderIcon(path: argv[2], text: argv[3], hue: CGFloat(Double(argv[4]) ?? 0.6))
    exit(0)
}

final class Delegate: NSObject, NSApplicationDelegate {
    let nick = (Bundle.main.object(forInfoDictionaryKey: "EntangleAccount") as? String) ?? ""
    let entangle = (Bundle.main.object(forInfoDictionaryKey: "EntangleBinary") as? String) ?? "entangle"
    let targets = [("Claude Desktop", "claude-desktop"), ("Claude CLI (Terminal)", "claude-cli"), ("VS Code", "claude-code")]

    func buildMenu() -> NSMenu {
        let menu = NSMenu(title: nick)
        let head = NSMenuItem(title: "Claude \u{2013} \(nick)", action: nil, keyEquivalent: "")
        head.isEnabled = false
        menu.addItem(head)
        menu.addItem(.separator())
        for (title, key) in targets {
            let item = NSMenuItem(title: title, action: #selector(launch(_:)), keyEquivalent: "")
            item.target = self
            item.representedObject = key
            menu.addItem(item)
        }
        return menu
    }

    func applicationDockMenu(_ sender: NSApplication) -> NSMenu? { buildMenu() }

    func applicationDidFinishLaunching(_ n: Notification) { popup() }

    func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows: Bool) -> Bool {
        popup()
        return false
    }

    func popup() {
        DispatchQueue.main.async {
            self.buildMenu().popUp(positioning: nil, at: NSEvent.mouseLocation, in: nil)
        }
    }

    @objc func launch(_ sender: NSMenuItem) {
        guard let target = sender.representedObject as? String else { return }
        if target == "claude-cli" {
            // Terminal needs a script to run; a .command file opens in the user's terminal.
            let script = NSTemporaryDirectory() + "entangle-claude-\(nick).command"
            let q = entangle.replacingOccurrences(of: "'", with: "'\\''")
            let body = "#!/bin/zsh -l\nexec '\(q)' launch claude-cli --account '\(nick)' --yes\n"
            try? body.write(toFile: script, atomically: true, encoding: .utf8)
            try? FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: script)
            NSWorkspace.shared.open(URL(fileURLWithPath: script))
            return
        }
        let p = Process()
        p.executableURL = URL(fileURLWithPath: entangle)
        p.arguments = ["launch", target, "--account", nick, "--yes"]
        let err = Pipe()
        p.standardError = err
        p.terminationHandler = { proc in
            if proc.terminationStatus != 0 {
                let msg = String(data: err.fileHandleForReading.readDataToEndOfFile(), encoding: .utf8) ?? ""
                DispatchQueue.main.async {
                    let a = NSAlert()
                    a.messageText = "Could not launch \(target) for \(self.nick)"
                    a.informativeText = msg
                    a.runModal()
                }
            }
        }
        try? p.run()
    }
}

let app = NSApplication.shared
let delegate = Delegate()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
