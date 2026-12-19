import AppKit
import ApplicationServices
import BridgeCore
import Carbon

private func editObserverCallback(
  _ observer: AXObserver,
  _ element: AXUIElement,
  _ notification: CFString,
  _ refcon: UnsafeMutableRawPointer?
) {
  guard let refcon else { return }
  let owner = Unmanaged<EditObserver>.fromOpaque(refcon).takeUnretainedValue()
  let name = notification as String
  Task { @MainActor in
    owner.handleNotification(name)
  }
}

/// Short-lived, single-element Accessibility observer that watches the text
/// field where go-voice just pasted a dictation for up to 10 seconds, capturing
/// only in-place user corrections and tearing down immediately on focus change,
/// app switch, secure input, or timeout.
@MainActor final class EditObserver {
  var enabled = true {
    didSet {
      if !enabled { stop(flush: false) }
    }
  }

  private let emit: ([String: Any]) -> Void
  private var workspaceToken: NSObjectProtocol?
  private var observer: AXObserver?
  private var appElement: AXUIElement?
  private var focusedElement: AXUIElement?
  private var activePID: pid_t = 0
  private var sessionId: UInt32 = 0
  private var appId = ""
  private var appName = ""
  private var window: EditWindow?
  private var latestValue: String?
  private var setupTask: Task<Void, Never>?
  private var debounceTask: Task<Void, Never>?
  private var expiryTask: Task<Void, Never>?

  init(emit: @escaping ([String: Any]) -> Void) {
    self.emit = emit
    startWorkspaceMonitor()
  }

  private static func isSelfBundle(_ bundleId: String) -> Bool {
    bundleId.hasPrefix("yz.sh.mygo-go-voice")
  }

  private func startWorkspaceMonitor() {
    if let current = NSWorkspace.shared.frontmostApplication {
      reportTargetApp(current, sessionId: nil)
    }
    workspaceToken = NSWorkspace.shared.notificationCenter.addObserver(
      forName: NSWorkspace.didActivateApplicationNotification,
      object: nil,
      queue: .main
    ) { [weak self] note in
      let app =
        note.userInfo?[NSWorkspace.applicationUserInfoKey] as? NSRunningApplication
        ?? NSWorkspace.shared.frontmostApplication
      guard let app else { return }
      Task { @MainActor [weak self] in
        guard let self else { return }
        self.reportTargetApp(app, sessionId: nil)
        if self.activePID != 0, app.processIdentifier != self.activePID {
          self.stop(flush: true)
        }
      }
    }
  }

  func reportTargetApp(_ app: NSRunningApplication?, sessionId: UInt32?) {
    guard let app else { return }
    let bid = app.bundleIdentifier ?? ""
    if bid.isEmpty || Self.isSelfBundle(bid) { return }
    let name = app.localizedName ?? bid
    var payload: [String: Any] = [
      "type": "target",
      "appId": String(bid.prefix(256)),
      "appName": String(name.prefix(256)),
    ]
    if let sessionId, sessionId > 0 {
      payload["sessionId"] = sessionId
    }
    emit(payload)
  }

  func observeAfterPaste(text: String, sessionId: UInt32, target: NSRunningApplication?) {
    stop(flush: true)
    guard enabled, !text.isEmpty, text.count <= 4000,
      let target, !target.isTerminated,
      !IsSecureEventInputEnabled(), AXIsProcessTrusted()
    else { return }

    let bid = target.bundleIdentifier ?? ""
    if Self.isSelfBundle(bid) { return }
    let pid = target.processIdentifier
    let name = target.localizedName ?? bid

    setupTask = Task { @MainActor [weak self] in
      try? await Task.sleep(for: .milliseconds(120))
      guard let self, !Task.isCancelled, self.enabled,
        !IsSecureEventInputEnabled(), AXIsProcessTrusted(),
        NSWorkspace.shared.frontmostApplication?.processIdentifier == pid
      else { return }
      self.attachObserver(text: text, sessionId: sessionId, pid: pid, appId: bid, appName: name)
    }
  }

  private func attachObserver(
    text: String, sessionId: UInt32, pid: pid_t, appId: String, appName: String
  ) {
    let appElem = AXUIElementCreateApplication(pid)
    guard let focused = Self.copyFocusedElement(of: appElem),
      !Self.isSecureField(focused),
      let baseline = Self.copyStringValue(of: focused),
      let editWin = EditWindow(
        inserted: text,
        postPasteValue: baseline,
        cursorUTF16End: Self.copyCursorEnd(of: focused))
    else { return }

    var created: AXObserver?
    guard AXObserverCreate(pid, editObserverCallback, &created) == .success,
      let obs = created
    else { return }

    let ptr = Unmanaged.passUnretained(self).toOpaque()
    let valErr = AXObserverAddNotification(
      obs, focused, kAXValueChangedNotification as CFString, ptr)
    guard valErr == .success || valErr == .notificationAlreadyRegistered else { return }
    _ = AXObserverAddNotification(
      obs, appElem, kAXFocusedUIElementChangedNotification as CFString, ptr)
    CFRunLoopAddSource(CFRunLoopGetMain(), AXObserverGetRunLoopSource(obs), .defaultMode)

    self.observer = obs
    self.appElement = appElem
    self.focusedElement = focused
    self.activePID = pid
    self.sessionId = sessionId
    self.appId = appId
    self.appName = appName
    self.window = editWin
    self.latestValue = nil

    self.expiryTask = Task { @MainActor [weak self] in
      try? await Task.sleep(for: .seconds(10))
      guard let self, !Task.isCancelled else { return }
      self.stop(flush: true)
    }
  }

  fileprivate func handleNotification(_ notification: String) {
    guard observer != nil, let focused = focusedElement, let appElem = appElement else { return }
    if IsSecureEventInputEnabled() {
      stop(flush: false)
      return
    }
    if notification == (kAXFocusedUIElementChangedNotification as String) {
      if let current = Self.copyFocusedElement(of: appElem), CFEqual(current, focused) {
        return
      }
      stop(flush: true)
      return
    }
    if notification == (kAXValueChangedNotification as String) {
      debounceTask?.cancel()
      // Wait through active Chinese/Japanese IME marked-text composition so raw
      // uncommitted pinyin letters are never mistaken for the user's edit.
      if Self.hasMarkedText(focused) {
        debounceTask = Task { @MainActor [weak self] in
          try? await Task.sleep(for: .milliseconds(2500))
          guard let self, !Task.isCancelled else { return }
          if let f = self.focusedElement, !Self.hasMarkedText(f),
            let v = Self.copyStringValue(of: f)
          {
            self.latestValue = v
          }
          self.stop(flush: true)
        }
        return
      }
      if let val = Self.copyStringValue(of: focused) {
        latestValue = val
      }
      debounceTask = Task { @MainActor [weak self] in
        try? await Task.sleep(for: .milliseconds(2000))
        guard let self, !Task.isCancelled else { return }
        self.stop(flush: true)
      }
    }
  }

  func stop(flush: Bool) {
    setupTask?.cancel()
    setupTask = nil
    debounceTask?.cancel()
    debounceTask = nil
    expiryTask?.cancel()
    expiryTask = nil

    let finalWindow = window
    var candidateValue = latestValue
    if flush, candidateValue == nil, let focused = focusedElement, !IsSecureEventInputEnabled(),
      !Self.hasMarkedText(focused)
    {
      candidateValue = Self.copyStringValue(of: focused)
    }
    let sid = sessionId
    let aid = appId
    let aname = appName

    if let obs = observer {
      if let focused = focusedElement {
        _ = AXObserverRemoveNotification(obs, focused, kAXValueChangedNotification as CFString)
      }
      if let appElem = appElement {
        _ = AXObserverRemoveNotification(
          obs, appElem, kAXFocusedUIElementChangedNotification as CFString)
      }
      CFRunLoopRemoveSource(CFRunLoopGetMain(), AXObserverGetRunLoopSource(obs), .defaultMode)
    }

    observer = nil
    appElement = nil
    focusedElement = nil
    activePID = 0
    sessionId = 0
    appId = ""
    appName = ""
    window = nil
    latestValue = nil

    guard flush, !IsSecureEventInputEnabled(),
      let editWin = finalWindow,
      let current = candidateValue,
      let edited = editWin.extract(from: current),
      edited.utf8.count <= BridgeLimits.text,
      editWin.inserted.utf8.count <= BridgeLimits.text
    else { return }

    var event: [String: Any] = [
      "type": "user-edit",
      "sessionId": sid,
      "original": editWin.inserted,
      "text": edited,
    ]
    if !aid.isEmpty {
      event["appId"] = String(aid.prefix(256))
    }
    if !aname.isEmpty {
      event["appName"] = String(aname.prefix(256))
    }
    emit(event)
  }

  private static func copyFocusedElement(of appElem: AXUIElement) -> AXUIElement? {
    var raw: CFTypeRef?
    guard
      AXUIElementCopyAttributeValue(appElem, kAXFocusedUIElementAttribute as CFString, &raw)
        == .success,
      let raw, CFGetTypeID(raw) == AXUIElementGetTypeID()
    else { return nil }
    return unsafeBitCast(raw, to: AXUIElement.self)
  }

  private static func isSecureField(_ element: AXUIElement) -> Bool {
    var raw: CFTypeRef?
    if AXUIElementCopyAttributeValue(element, kAXSubroleAttribute as CFString, &raw) == .success,
      let subrole = raw as? String, subrole == (kAXSecureTextFieldSubrole as String)
    {
      return true
    }
    return false
  }

  private static func copyStringValue(of element: AXUIElement) -> String? {
    var raw: CFTypeRef?
    guard AXUIElementCopyAttributeValue(element, kAXValueAttribute as CFString, &raw) == .success,
      let value = raw as? String, value.count <= EditWindow.maxDocumentCharacters
    else { return nil }
    return value
  }

  private static func copyCursorEnd(of element: AXUIElement) -> Int? {
    var raw: CFTypeRef?
    guard
      AXUIElementCopyAttributeValue(element, kAXSelectedTextRangeAttribute as CFString, &raw)
        == .success,
      let raw, CFGetTypeID(raw) == AXValueGetTypeID()
    else { return nil }
    let axVal = unsafeBitCast(raw, to: AXValue.self)
    var range = CFRange()
    guard AXValueGetValue(axVal, .cfRange, &range), range.location >= 0, range.length >= 0 else {
      return nil
    }
    return range.location + range.length
  }

  private static func hasMarkedText(_ element: AXUIElement) -> Bool {
    var raw: CFTypeRef?
    guard
      AXUIElementCopyAttributeValue(element, "AXMarkedTextRange" as CFString, &raw) == .success,
      let raw, CFGetTypeID(raw) == AXValueGetTypeID()
    else { return false }
    let axVal = unsafeBitCast(raw, to: AXValue.self)
    var range = CFRange()
    guard AXValueGetValue(axVal, .cfRange, &range) else { return false }
    return range.length > 0
  }
}
