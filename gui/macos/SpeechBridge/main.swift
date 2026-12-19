import BridgeCore
import Darwin
import Foundation

let outputLock = NSLock()
func emit(_ object: [String: Any]) {
  guard var data = try? JSONSerialization.data(withJSONObject: object), data.count <= BridgeLimits.line else {
    return
  }
  data.append(10)
  outputLock.lock()
  defer { outputLock.unlock() }
  FileHandle.standardOutput.write(data)
}
let (commands, commandSink) = AsyncStream<Command>.makeStream(
  bufferingPolicy: .bufferingOldest(128))
let parent = getppid()
let watchdog = DispatchSource.makeProcessSource(
  identifier: parent, eventMask: .exit, queue: .global())
watchdog.setEventHandler { exit(0) }
watchdog.resume()
if getppid() != parent { exit(0) }
let input = FileHandle.standardInput
let inputQueue = DispatchQueue(label: "yz.sh.mygo-go-voice.speech-stdin")
var inputBuffer = Data()
var inputFinished = false
input.readabilityHandler = { handle in
  inputQueue.async {
    guard !inputFinished else { return }
    let data = handle.availableData
    if data.isEmpty {
      inputFinished = true
      handle.readabilityHandler = nil
      commandSink.finish()
      return
    }
    inputBuffer.append(data)
    var cursor = inputBuffer.startIndex
    while !inputFinished, cursor < inputBuffer.endIndex,
      let end = inputBuffer[cursor...].firstIndex(of: 10)
    {
      let line = Data(inputBuffer[cursor..<end])
      cursor = inputBuffer.index(after: end)
      guard let command = try? Command(data: line) else { exit(2) }
      switch commandSink.yield(command) {
      case .enqueued: break
      case .dropped, .terminated: exit(2)
      @unknown default: exit(2)
      }
    }
    if cursor > inputBuffer.startIndex, cursor <= inputBuffer.endIndex {
      inputBuffer.removeSubrange(inputBuffer.startIndex..<cursor)
    }
    if inputBuffer.count > BridgeLimits.line { exit(2) }
  }
}
Task { @MainActor in
  let service = SpeechService(emit: emit)
  for await command in commands {
    if [
      "warmup", "prewarm", "insert", "permissions", "request-permission", "style-summary",
    ].contains(command.type) {
      Task { @MainActor in await service.handle(command) }
    } else {
      await service.handle(command)
    }
  }
  if let id = service.identity.active { await service.cancel(id) }
  exit(0)
}
RunLoop.main.run()
