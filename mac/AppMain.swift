import Cocoa
import WebKit

class AppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate {
	var window: NSWindow!
	var server: Process?

	func applicationDidFinishLaunching(_ n: Notification) {
		startServer()
		window = NSWindow(
			contentRect: NSRect(x: 0, y: 0, width: 1240, height: 820),
			styleMask: [.titled, .closable, .miniaturizable, .resizable],
			backing: .buffered, defer: false)
		window.title = "DarkStory Sessions"
		window.minSize = NSSize(width: 760, height: 560)
		window.delegate = self
		let web = WKWebView(frame: window.contentView!.bounds)
		web.autoresizingMask = [.width, .height]
		window.contentView!.addSubview(web)
		window.center()
		window.makeKeyAndOrderFront(nil)
		NSApp.activate(ignoringOtherApps: true)
		loadWhenReady(web, tries: 0)
	}

	func startServer() {
		// Go server binary lives next to this executable in Contents/MacOS
		let srv = Bundle.main.bundleURL
			.appendingPathComponent("Contents/MacOS/dsserver")
		let p = Process()
		p.executableURL = srv
		p.arguments = ["-no-browser"]
		do {
			try p.run()
			server = p
		} catch {
			FileHandle.standardError.write("dsserver launch failed: \(error)\n".data(using: .utf8)!)
		}
	}

	func loadWhenReady(_ web: WKWebView, tries: Int) {
		var req = URLRequest(url: URL(string: "http://127.0.0.1:47190/api/status")!)
		req.timeoutInterval = 0.4
		URLSession.shared.dataTask(with: req) { _, resp, _ in
			DispatchQueue.main.async {
				if (resp as? HTTPURLResponse)?.statusCode == 200 {
					web.load(URLRequest(url: URL(string: "http://127.0.0.1:47190/")!))
				} else if tries < 60 {
					self.loadWhenReady(web, tries: tries + 1)
				} else {
					web.loadHTMLString(
						"<body style='background:#0a1119;color:#eaf2f0;font-family:sans-serif;display:flex;align-items:center;justify-content:center;height:100vh;margin:0'><h2>server ไม่ตอบสนอง — ลองเปิดใหม่</h2></body>",
						baseURL: nil)
				}
			}
		}.resume()
	}

	func applicationWillTerminate(_ n: Notification) {
		server?.terminate()
	}

	func applicationShouldTerminateAfterLastWindowClosed(_ s: NSApplication) -> Bool {
		return true
	}
}

let app = NSApplication.shared
let delegate = AppDelegate()
app.delegate = delegate
app.setActivationPolicy(.regular)
app.run()
