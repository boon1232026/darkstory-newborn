import Cocoa
import WebKit

class AppDelegate: NSObject, NSApplicationDelegate, NSWindowDelegate {
	var window: NSWindow!
	var web: WKWebView!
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
		web = WKWebView(frame: window.contentView!.bounds)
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
				} else {
					if tries == 40 {
						self.showError(web)
					}
					// keep retrying in the background — swap to the real UI
					// as soon as the server answers
					self.loadWhenReady(web, tries: tries + 1)
				}
			}
		}.resume()
	}

	func showError(_ web: WKWebView) {
		web.loadHTMLString("""
			<body style="background:#0a1119;color:#eaf2f0;font-family:sans-serif;
			  display:flex;flex-direction:column;align-items:center;justify-content:center;height:100vh;margin:0">
			  <h2>server ไม่ตอบสนอง</h2>
			  <button onclick="window.location.href='http://127.0.0.1:47190/'"
			    style="background:#4fe3b1;color:#06251b;border:none;border-radius:8px;
			    padding:10px 28px;font-size:16px;font-weight:700;cursor:pointer">ลองใหม่</button>
			</body>
			""", baseURL: nil)
	}

	func applicationShouldHandleReopen(_ sender: NSApplication, hasVisibleWindows flag: Bool) -> Bool {
		window.makeKeyAndOrderFront(nil)
		web.load(URLRequest(url: URL(string: "http://127.0.0.1:47190/")!))
		return true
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
