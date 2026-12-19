<p align="right">
  <a href="CHANGELOG.zh_CN.md">简体中文</a> · <strong>English</strong>
</p>

# Changelog

## Unreleased

- Publish go-voice 0.11.0 with three-stage adaptive input-habit learning, clickable word-level correction on Overview and History, window minimization with Dock visibility while open/minimized, localized header notices, startup/latency optimizations, and the YiYan display name; refresh the website download links.

- go-voice: add adaptive input-habit learning across three layers: (1) Rime-style logical-tick exponential-decay frecency and per-application (`bundleIdentifier`) vocabulary ranking, phrase-level polyphone disambiguation (`phrase-pinyin-data`), weighted Mandarin initial/final acoustic distance, SymSpell symmetric-delete fuzzy lookup, and Chinese-to-English transliteration recall beyond Top 100 hints; (2) an optional 10-second single-element Accessibility post-insertion edit observer (`AXObserver`, torn down immediately on focus change, app switch, secure input, or timeout) with token-level Myers diff and word-boundary expansion that learns corrected proper nouns with capsule Undo and promotes recurring non-common error pairs into local replacement rules; and (3) PRELUDE/CIPHER-style Okapi BM25 few-shot edit retrieval, user-editable per-application style preferences consolidated offline or via local `FoundationModels` / remote refinement, plus an opt-in dynamic hotword switch (off by default) for supported online recognizers (Doubao Seed-ASR 2.0, Alibaba Cloud Omni Realtime, Qwen3-ASR-Flash, and OpenAI-compatible transcription). Verified by Go and Swift host tests; live Accessibility notifications across third-party apps on macOS remain unverified.

- go-voice: segment recent deliveries on Overview and entries on History into clickable words using local Jieba and personal vocabulary overlays, with an anchored correction popover to fix misheard words or phrases (including one-click adjacent-word merging), preserve the original recognition transcript, and save the pair into fixed replacement rules while automatically unlearning any mistakenly auto-learned source term.

- go-voice: localize all session, clipboard-fallback, refinement-degradation, and bridge status notices into Chinese, silence routine completion codes (`inserted`, `refined`, `disabled`), move non-routine notices out of the bottom floating toast into a quiet dismissible header caption, and auto-clear transient notices after four seconds or on the next dictation.

- go-voice: keep the main window always on top while visible, support window minimization (yellow traffic-light button, double-click minimize, and Cmd+M) with a Dock icon shown whenever an app window is open or minimized, hide the Dock icon only when the window is closed to the menu bar (or launched hidden at login), restore and focus directly on reopen, and apply the same floating behavior to auxiliary app windows.

- go-voice: improve startup speed, speech recognition and refinement latency, memory footprint, and idle CPU usage. Native helpers now start concurrently off the UI thread with `FirmwareHelper` launched on demand and stopped when idle; segmentation uses a zero-reload flat-trie engine instead of rebuilding C++ dictionaries across custom-word snapshots; public dictionaries and personal lexicons use compact flat indexes and cached pinyin lookups; local FoundationModels sessions, segmentation, public dictionaries, and Jev HTTPS connections pre-warm while the user is speaking; paste AppleScript compilation is cached; and idle timer/watchdog polling in the app and Swift helpers is replaced with event-driven wakeups.

- go-voice: the installed app is called YiYan everywhere. Finder, the Dock, Launchpad, Spotlight, Login Items, permission prompts, the update window and the disk image volume now show the Chinese name instead of go-voice; the bundle file stays go-voice.app so that updates replace it in place. Checked through LaunchServices on a debug build; the release disk image and an update from 0.10.1 remain unverified.

- Publish go-voice 0.10.1 with bundled firmware 0.3.1, the transparent sidebar logo and MyGo 0.9.1; pin the MyGo command as a Go tool so its dependencies stay in go.sum; refresh the website download links.

- Publish go-voice 0.10.0 with 30-minute sessions, dictation history and the blue app icon; refresh the website download links.

- go-voice: record up to 30 minutes per session instead of 5. At the limit the recording ends and is recognized and inserted instead of being cancelled, and the capsule counts down the last minute. Engines that accept less keep a shorter limit: 3 minutes 50 seconds for qwen3-asr-flash (10 MB request bound) and 10 minutes for Omni Realtime. A dictation longer than 8,000 characters skips Jev and AI refinement and inserts the recognized text. The SpeechBridge pipe now carries texts of a 30-minute dictation. Verified by host and Swift tests only; long recordings with each engine, on a Mac and with the badge, remain unverified.

- go-voice: History page and menu-bar Recent menu. The recognized text of every session of the last 7 days is kept on the Mac, including sessions that were cancelled, failed, disconnected or interrupted by quitting, so words are not lost; entries can be searched, opened, copied, deleted or cleared. The menu bar copies one of the latest five with a click. Only text is stored, in `history.json` with mode 0600; audio is never stored. Verified by host tests only; the page and menu on a Mac remain unverified.

- Firmware 0.3.1: when the host ends a session while the device still captures (its recording limit or a cancel), the device stops capturing as an UP click would. Built with ESP-IDF 5.5.3 (Docker image `espressif/idf:v5.5.3`) and bundled with go-voice 0.10.1; not verified on a device.

- YiYan: the app icon now has a blue background instead of the gray tile macOS 26 draws behind a transparent icon. Not yet checked in Finder or the Dock on a Mac.

- Publish go-voice 0.9.0 with automatic vocabulary learning, long-text layout and a custom push-to-talk hotkey; refresh the website download links.

- YiYan: Long Text Layout switch on the AI Refinement page. In every refinement mode, a long dictation is laid out as its main sentence followed by a bulleted list of the points the speaker listed, even when they were said as one sentence separated by commas, or as short paragraphs, without rewording. Off by default. Verified by host tests only; model output on a Mac remains unverified.

- YiYan: learn new words. After a dictation is inserted, names and terms the vocabulary lacks join it as Auto terms, and the capsule shows them with Undo for four seconds. With AI refinement on, the refinement model names them in the same request, so Chinese names are learned too; with refinement off, a local rule picks up English names such as Plaud, GPT-4o or iPhone. Undone or deleted words are not learned again; the Terms tab can turn learning off. Verified by host tests only; model answers and the capsule on a Mac remain unverified.

- go-voice: custom push-to-talk hotkey. The General page gains a Custom option next to the presets: pick any two to four of ⌘ ⌃ ⇧ ⌥ as the chord held to record. A chord with fewer than two modifiers is not saved. Verified by host and Swift tests only; the event tap on a Mac remains unverified.

- Publish go-voice 0.8.0 with the YiYan rebrand, bundled firmware 0.3.0 and the USB reset fix; refresh the website download links.

- Firmware 0.3.0 and go-voice: rebrand to YiYan. The device screen shows the YZ round logo and its Chinese YiYan caption, advertises as "Yi Yan" over BLE, and the desktop app, menu bar, website and icons use the new logo and name. Firmware built and host-tested only; not verified on a device.

- Publish go-voice 0.7.1 with the bundled starter vocabulary for users without a vocabulary file. Preserve existing vocabulary, and refresh release notes and website downloads.

- Ship a default vocabulary with go-voice: 16 terms and 15 replacements (company and product names, work terms and their common misrecognitions). A first run without a `vocabulary.json` starts from them; an existing vocabulary file is never changed. Verified by host tests only.

- Publish go-voice 0.7.0 with the verified USB application installer, an optional Mac microphone hotkey and the upgraded updater. Refresh the website download links and release notes, and explain the optional microphone path and its permissions.

- Fix USB firmware installation stopping with `RECOVERY_MARKER_MISSING` on a supported five-partition device. The desktop installer now uses the same bounded ROM application-write flow for both supported layouts, without requiring a bootloader log marker. It retains chip, security, flash-size, image-digest and partition checks, device checksum verification and reset; it preserves the existing bootloader, identity, resources and Recovery storage. The mini-program merged-firmware Recovery contract remains enforced.

- Add a hold-to-talk hotkey to go-voice: hold Shift+Option alone anywhere in macOS to record with the Mac microphone, and release to recognize and insert with the chosen engine, refinement and capsule. The General page chooses another chord or turns it off; any other key pressed while holding cancels, so shortcuts with the same modifiers still work. Microphone is an optional grant on the Permissions page, asked for on first use. Verified by host and Swift tests only; recording and the event tap on a Mac remain unverified.

- Upgrade go-voice from MyGo 0.5.5 to 0.7.3 and require Go 1.27.3. Update release packaging for the new DMG filename. The updater checks about 10 seconds after each launch and then daily, stages verified updates until the app exits, and relaunches through LaunchServices.

- Publish go-voice 0.6.2 with USB support for both the original five-partition template and the measured nine-partition resource layout, and refresh the website download buttons, fallback version labels and release feed.

- Refresh the website download buttons, fallback version labels and release feed for go-voice 0.6.1, the macOS 26 compatibility fix.

- Fix go-voice's macOS 26 build compatibility in 0.6.1: pin C/C++ compilation and linking to the declared minimum instead of inheriting the build machine's newer SDK default. Check the actual arm64 Mach-O minimum for the app and all three helpers, including the update archive. Installation and dictation on a macOS 26 Mac still require device acceptance.

- Prepare `go-voice` 0.6.0 with Doubao streaming recognition, editor-style structured refinement, saved-key hints, provider routing and streaming for refinement, and the new Omni region settings; refresh the website recognition copy and 0.6.0 download links.

- Add two options to the go-voice refinement page for OpenAI-compatible endpoints. Provider routing sends the only, order and ignore lists (and allow_fallbacks false on request) as the top-level provider object that gateways such as DTMaaS use to choose among the providers of one model; nothing is sent while the lists are empty. A stream switch requests server-sent events for both Chat Completions and Responses and collects the whole text, for services and models that only answer streamed requests; the result is still checked and inserted at once, so it is not faster. Streaming was checked against DeepSeek in both formats; routing was checked only by host tests, not against a live DTMaaS.
- Show in go-voice when an API key is already saved: an empty key field on the refinement, speech recognition and Jev pages says Keychain holds one and that leaving the field empty keeps it. The recognition engine drop-down now lists each provider once, and a provider's models are chosen in its card under one shared API key field, so changing between Alipay MaaS or Doubao models never asks for the key again; switching providers restores each one's typed key, model and drafted Omni address. The status pill and the device page now name the chosen online recognition provider instead of always Alipay MaaS.

- Change the go-voice Alibaba Cloud Omni Realtime default model to `qwen3.8-omni-flash-realtime` and replace the free-form endpoint with a region (Beijing or Singapore) plus workspace ID, showing the resulting address; Custom still accepts a full WSS address. The global DashScope address is no longer a default, so existing Omni users must enter a workspace ID once, and a saved model name is kept. Live service behavior remains unverified.

- Add Volcengine Doubao streaming speech recognition to `go-voice` (bidirectional binary WebSocket protocol, `X-Api-Key` authentication) with two resource choices: Streaming ASR 2.0 in the hour and concurrency plans. It shows partial text while you speak and takes the reply flagged as last as the final transcript; its API key has its own Keychain account, Test Connection sends only silence, and failures end the session without switching engines. Choosing it sends each session's audio to Volcengine, without vocabulary. Verified against a local protocol peer only; the live service is unverified.

- Give go-voice structured refinement an editor's authority: it corrects misheard words from context and general knowledge beyond the vocabulary and candidates, including real words that do not fit the sentence, such as a common verb heard in place of a similar-sounding one (a well-known name heard in place of another may still be kept), keeps only what the speaker finally said after taking something back, and smooths broken grammar before adding paragraphs or lists. Its fidelity check accepts these larger edits while still refusing summaries, answers and invented text; names and light modes are unchanged. Live model quality remains unverified.

- Prepare `go-voice` 0.5.0 with default-enabled Common and IT public dictionaries and complete personal-vocabulary retrieval. Add a dedicated website vocabulary section with counts, sources, controls and privacy behavior, and refresh the download links and release notes.

- Ship a read-only common-word pack (96,336 Jieba terms) and an IT pack (12,854 THUOCL terms), both enabled by default. Manage them in Vocabulary > Public Dictionaries; changes apply to the next dictation. Precompiled readings load into a cached worker index. Public candidates retain source/frequency evidence without becoming protected personal names; they never consume recognition hints or overwrite personal vocabulary. Bundle pinned-source provenance and MIT attribution. Real model correction quality remains unverified.

- Separate go-voice recognition hints from correction vocabulary: Apple recognition keeps Top 100, while local pinyin retrieval searches all terms and replacement targets. Preserve complete competing candidate sets, correctly spelled names and active-session snapshots; retain the original when context does not support a correction. Add 40 authored regression seeds, an opt-in live evaluation reporting recovered and broken cases separately, and retrieval benchmarks. Live correction quality remains unverified.

- Prepare `go-voice` 0.4.0 with firmware version reminders, local word-boundary vocabulary correction, improved Jev checks and lower standby draw; refresh the website copy and 0.4.0 download links.

- Show the device and bundled firmware versions on the firmware page, with an update reminder and a sidebar badge when the connected device is older than the copy packaged in go-voice. Device firmware is now 0.2.0 so that reminder can distinguish this standby-power build from 0.1.0.

- Extend gojieba to the `go-voice` vocabulary and replacement pipeline. Unique replacement targets fill unused Top 100 contextual slots after ranked terms; the active Chinese words customize the local dictionary for Jev and ordinary refinement. Refine with word-boundary hints even when Jev is off, and protect correctly spelled longer terms. Final correction also matches explicitly configured Chinese sources split by horizontal whitespace, using complete dictionary tokens without crossing punctuation or line breaks. This local correction works with both AI refinement and Jev off; live previews keep literal replacement behavior. Dictionary changes and final correction run on workers with copied vocabulary data.

- Improve `go-voice` Jev vocabulary checks with local gojieba segmentation and complete dictation context. Each occurrence compares all overlapping homophone candidates against keeping the original, applying a replacement or protecting the original only when that choice reaches 70%. Word boundaries are hints, so fragmented unfamiliar names remain candidates. Requests now send the full transcript, segmentation and matching candidates to the selected provider; no audio or unrelated vocabulary is sent. Long requests are skipped without truncating context. Bundle the pinned dictionaries and enable CGO for packaged builds; live model quality remains unverified.

- Cut firmware standby draw: ADC keys slow from 20 ms to 50 ms while the screen is off, the ES8311 microphone path fully closes after five quiet seconds, and the ST7789 enters sleep (DISPOFF/SLPIN) when the backlight is off. A first key after screen-off can take about 50 ms longer, the first talk after codec sleep may include the analog startup transient, and screen wake waits 120 ms for SLPOUT. Measured current savings remain a device check.

- Add an AI Passport hardware introduction and purchase section to the website, with a full-size WeChat Shop image, the official product link, and a purchase shortcut from the app download section. Prices follow the current shop listing.

- Remove the unused standalone Vokie plugin and its package checks. Go Voice continues to use its own native helpers and protocol tests. Add upstream acknowledgements to the README and retain all applicable license notices.

- Prepare `go-voice` 0.3.0 with Omni Realtime WebSocket dictation, separate debug identities and the Bun watch entry point; refresh the website's recognition overview and 0.3.0 download links, and show its introduction and release history in Simplified Chinese only.

- Add a root `package.json` with `bun run dev` to launch the existing signed debug watch session: Go source and configuration changes rebuild and restart the app, and Ctrl+C stops the session. No JavaScript dependencies are required.

- Add Alibaba Cloud Omni Realtime WebSocket dictation to `go-voice`, with configurable WSS endpoint and model, provider/endpoint-specific Keychain credentials, input transcription previews and manual submission on key release. Consume input transcription only, without generating assistant replies; connection testing sends silence and failures do not switch engines.
- Build local macOS apps as `go-voice-debug.app` with bundle identifier `yz.sh.mygo-go-voice.debug` and `.debug` identifiers for all three native helpers. Debug builds use a separate staged configuration and no updater, preserving the release identity and separating macOS permission records. A stable signing certificate is still needed to retain debug permissions across rebuilds.

- Add the `go-voice` product website at `go-voice.yzsaas.net` (`website/`): a dark, bilingual introduction to the app and the FoloToy AI Passport, with the latest Apple silicon DMG and release notes generated from published releases. It is deployed to Cloudflare Workers with the `cf` CLI.

- Add an optional Jev check of homophone corrections to the `go-voice` vocabulary (new Jev tab, off by default). For each span that sounds like a Chinese vocabulary term, TypeSafe's Jev returns the probability that you said the term: likely spans are replaced by code, unlikely ones are kept and AI refinement is told not to change them, and only the uncertain are left to refinement. It works with TypeSafe or any provider of its System One API, such as Alipay MaaS (`jev-1.13`), whose endpoint and model you can enter. It sends the matching spans with some surrounding text and the matching terms to that provider, never audio; it is skipped after 4 seconds or on failure. Each endpoint's API key is kept in Keychain, and Test Connection shows how Jev judges a fixed sample.

- The `go-voice` dictation capsule now shows the words being recognized on its own fixed-width line instead of only asking you to speak: the newest words slide in at the right and older ones scroll out to the left. Apple's local recognizer now reports the words about once a second while you speak, instead of all at once after you release the key. The preview bubble above it now appears only during AI refinement, with the ASR original to be inserted. The capsule and its bubble no longer cast a shadow.

- Add an Open at Login switch to the new General page of `go-voice` (the App section of the sidebar). It adds the app to the macOS login items, follows changes made in System Settings, and guides you to Login Items when macOS asks you to allow it. Started at login, go-voice stays in the menu bar without opening its window, unless a required permission is missing.

- Add online speech recognition to `go-voice`: a drop-down on the new Speech Recognition page chooses Apple's local SpeechAnalyzer (default) or an Alipay MaaS model: Fun-ASR or Paraformer v2, which stream the audio while you speak and show text as it is recognized, or the non-streaming Qwen3-ASR-Flash, which recognizes the whole recording after you release the key. Their API key is kept in Keychain, Test Connection sends only half a second of silence, and a failure ends the session with its reason instead of falling back. Choosing an online model sends each session's audio to Alipay MaaS.

- Add a Quit button to the right of the `go-voice` sidebar's connection card, so the app can be quit from the window as well as the menu bar. It is disabled while firmware is installing, so a write cannot be interrupted.

- Add one-click Import and Export of the `go-voice` vocabulary as JSON, next to the Terms and Replacements tabs. Export writes terms with their lock and weight and all replacements to one file; Import merges a file, adding new entries, updating existing ones, removing nothing and skipping invalid or conflicting entries, then reports what it did. A file of another format leaves the vocabulary unchanged.

- Say why `go-voice` ended a session whose audio broke off: no audio for 3 seconds, the 5-minute limit, a sequence past the session limit, too many out-of-order frames, or more than 100 lost frames, in Chinese, instead of one English message for all of them. The limits themselves are unchanged.

- Focus the default light refinement of `go-voice` on what dictation needs: correct vocabulary terms first, then remove meaningless fillers (interjections, pause words, false-start repetitions, stray single letters recognized from a hesitation) and fix punctuation, without rephrasing, reordering or adding content. Fillers that carry meaning are kept. The fidelity check no longer reverts outputs that only dropped fillers, and still refuses deleted content. The mode row now explains the selected mode.

- Add replacement rules to the `go-voice` vocabulary, on a Replacements tab next to Terms: enter an original, the spelling recognition writes, and its replacement in two fields, and live and final recognition results apply the rule locally, without AI, before the capsule preview, insertion and refinement. Latin originals ignore case and match whole words; an original cannot be a term or have two rules. Rules can be edited and deleted from the list. A rule also applies to what another rule wrote next to the dictation, and to the AI-refined text, so the model cannot restore a misrecognition. With refinement off, the replaced text is inserted directly.

- Turn thinking off for `go-voice` remote refinement and make vocabulary correction take priority. Requests send the common parameters that disable thinking, retry with fewer of them when a provider refuses them (HTTP 400/422), remember the accepted level per endpoint and model, and strip inline `<think>` blocks. Before calling the model, pinyin matching (with z/zh, c/ch, s/sh, n/l and -n/-ng folded) lists the spans that sound like a Chinese vocabulary term as candidates, and the prompt tells the model to prefer the vocabulary term. Test Connection reports the time taken, whether thinking-off was accepted, and a sample with a spelling and a homophone correction. Adds go-pinyin (MIT). Behaviour with real providers remains a user check.

- Add a text preview to the `go-voice` dictation capsule: a bubble above it shows up to three lines of the newest recognized text at a readable size while you speak, then the ASR original while AI refinement runs, so you can decide whether to insert it directly. The capsule line now shows the session status. Appearance over real apps remains a user check.

- Make every `go-voice` refinement mode correct names and terms against the vocabulary, not only the proper-name mode: misrecognized homophones, Chinese transliterations of English terms, capitalization and spacing are replaced with the vocabulary spelling, without adding unspoken terms. The fidelity check no longer reverts such corrections to the ASR original (for example a Chinese transliteration replaced by "Go Voice"), while outputs made of vocabulary terms in place of the dictation are still refused. Test Connection now shows the correction in its sample. Quality on real models remains a user check.

- Confirm every action of the `go-voice` AI refinement page below its buttons: Save Settings, Save to Keychain and Delete Credential now report success or the reason for failure in Chinese instead of saving silently or showing an English toast, and the message hides once the form changes. Save Settings also stores a typed API key in Keychain, so a key entered before saving is no longer lost, and warns when the remote engine still lacks an HTTPS endpoint or model.

- Add Test Connection to the `go-voice` AI refinement page. It checks the OpenAI-compatible interface as currently filled in, before saving, with the typed or saved API key, sending only a fixed sample sentence. Success shows the refined sample; failures name the likely cause, such as an invalid key (HTTP 401/403), a wrong endpoint path or model (HTTP 404), rate limits, server errors, timeouts, or a reply in the other API format. Covered by HTTPS mock-server tests; a real provider remains a user check.

- Replace the always-visible `go-voice` device toolbar with buttons in the device card that appear only when they apply: Scan for nearby devices without a device, Rescan when disconnected, Cancel this speech during a session, and Prepare the speech model again only after preparation failed. A connected device is rescanned from the device list. The model status in the toolbar is now Chinese, and its dot turns green when the model is ready and red when it is unavailable.

- Remove the separate V1 unauthenticated-connection warning from the `go-voice` device page. The connection remains unauthenticated and is not described as authenticated or encrypted.

- Add signed updates and notarized releases to `go-voice`. Release builds are signed with the Developer ID and hardened runtime (nested helpers included), notarized and stapled, and update themselves through MyGo's native update window from Ed25519-signed archives and deltas in `go-voice-v*` GitHub releases, checking daily; Check for Updates… in the menu bar opens it, and debug builds explain that they do not update. `gui/scripts/release.sh` validates, builds with `build.sh --release`, verifies signatures, staples and Gatekeeper, and uploads a draft release with the manifest last. The firmware workflow now ignores `go-voice-v*` tags. Release notes live in `gui/docs/CHANGELOG.md`; an actual notarized release and an installed update remain user checks.

- Make `go-voice` a menu-bar app: no Dock icon (`LSUIElement`), a template menu-bar icon derived from the transparent white logo, and a menu with Settings… (shows the main window), a placeholder Check for Updates… dialog, and Quit. Closing the main window hides it instead of quitting, while quitting is never blocked by hidden windows. Privacy prompts now name FoloToy AI Passport instead of a badge.

- Add a floating dictation capsule to `go-voice`, built on a MyGo panel shown without the keyboard at the bottom centre of the active display: cancel (Escape claimed system-wide only during a session), a mini waveform, the newest words of the live transcript, and a confirm button that skips AI refinement and inserts the ASR original. The capsule hides before every paste so insertion targets the dictated app; cancelled or failed sessions show their reason briefly. Behaviour over real target apps remains a user check.

- Label the `go-voice` remote refinement engine as an OpenAI-compatible interface and let users choose Chat Completions (default, `/chat/completions`) or Responses (`/responses`, sent with `store: false`). The selected path is shown beside the selector; older settings without a choice keep Chat Completions. Request/response formats are unit-tested; calls against a real provider remain a user check.

- Add a permissions onboarding to `go-voice`. Helpers report Bluetooth, Speech Recognition, Accessibility and Automation (System Events) grants through a validated `permission` event; a Permissions page shows each state, requests what macOS can still prompt for and otherwise opens the matching Privacy & Security pane, refreshing while any is missing. The app opens the page when a required grant is missing at launch and the device page links to it. Speech Recognition is no longer requested when a session starts, so a missing grant ends the session with a clear reason instead of `Speech start timeout`. Real TCC prompts and grants remain a user check; ad-hoc signed rebuilds may require Accessibility to be granted again.

- Fix `go-voice` USB firmware preflight always stopping before any write: espflash returns ROM READ_FLASH_SLOW data with the ESP32-C3 status trailer, which the partition-table/bootloader read rejected. FirmwareHelper now accepts exactly 64 data bytes plus a 0/2/4-byte trailer and keeps the first 64. The firmware page also shows the helper error code and failed stage. The fix is unit-tested; a real device preflight/write is still unverified.

- Redesign the `go-voice` interface on MyGo v0.5.5 as a dark-only macOS 26 app: a floating Liquid Glass sidebar with inset traffic lights, a toolbar over the soft scroll edge, grouped-inset sections, white primary and graphite secondary capsules, and capsule segmented controls. A hero card holds one waveform well that follows the session: dim dots while idle, orange FoloToy AI Passport bars mirrored from the newest peak while recording, and an orange pulse during recognition, refinement and insertion, with duration/RMS/peak below. Recording-state gates are unchanged; actions that the app would refuse are now shown disabled. Add view tests, page snapshots and the golang.org/x/text BSD notice required by the upgrade. Appearance on a real macOS 26 display remains a user check.

- Add native USB firmware installation to `go-voice`: a pinned Rust `FirmwareHelper` using `espflash` 4.6.0, a strict bounded NDJSON Go bridge and fourth MyGo page, signed app-only firmware resources and manifest, and fail-closed ESP32-C3/8 MB/security/partition/Recovery preflight. The only flash mutation is the verified factory application at `0x10000`; erase-all and writes to bootloader, partition table, NVS, PHY, `cardid`, or permanent Recovery are absent. Add cross-language manifest tests, real USB enumeration evidence, Rust/Go/Swift/package/signature gates, and the serialport MPL-2.0 notice. Actual device preflight/write/reset and interrupted-write Recovery remain hardware acceptance items.

- Simplify the Go Voice logo and `go-voice` application icon to a soft Gopher with a curious tilt, expressive eyes, small front teeth and tucked paws, plus a lower-right microphone identifying voice input. Keep the artwork white and make all original black areas transparent, preserving antialiased edges and improving contrast on the dark device screen. Preserve the original generated character artwork and derive the desktop PNG and 64x64 RGB565 firmware asset from the same source. Give the desktop icon an opaque black rounded background while retaining the transparent white firmware logo; separate app-icon generation preserves this distinction. Rebuild and verify the merged firmware to include the current logo.

- Implement the MyGo-based `go-voice` macOS 26+ Apple Silicon host for Go Voice: product-owned CoreBluetooth helper, strict BLE V1/IMA-ADPCM session layer, live waveform/level/duration/transcription/frame diagnostics, dynamic vocabulary, SpeechAnalyzer/SpeechTranscriber, Apple FoundationModels and explicitly selected OpenAI-compatible refinement, Keychain credentials, and fail-safe cross-application insertion. Add `./tools/validate.sh --gui` to build an ad-hoc signed `go-voice.app` and run Go/Swift host tests. Runtime acceptance fixed both helpers waiting for a full buffer or EOF on persistent stdin, packaged them as signed nested app bundles for TCC, kept the physical main runloop alive for Speech, and corrected PTT deduplication so consecutive firmware sessions may reuse control sequence 0/1 without being discarded. Physical FoloToy AI Passport endurance and end-to-end insertion acceptance remains outstanding.

- Introduce Go Voice phase-one firmware from Vokie commit `ce26ea043251102155e54bc9503eb8133d5cafa8`: own BLE UUIDs, Go Voice advertising/status text, user-provided 64x64 RGB565 artwork, and the existing Montserrat 20 title font. Keep BLE V1 framing, keys, power, reference startup sound/preemption, and protected partitions unchanged. See [scope and provenance](go-voice-firmware.md); independent startup-sound authorization is required before release.

- Explicitly mute and power down the speaker DAC before pausing its clocks, while keeping microphone bias/filter state. A zero playback volume now disables the output; only deliberate playback can re-enable it with a running stream. Verify output registers and keep the stream awake for retry if the transition fails. This addresses an unsafe idle-output path identified while investigating intermittent post-flash noise; acoustic reproduction remains a device check.

- Execute short button actions on debounced release instead of waiting for double-click classification. Consecutive taps remain separate actions; OK keeps its 650 ms long-press clear/cancel behavior even after a quick tap, without deleting again on release.

- Protect the native USB Serial/JTAG console with a no-light-sleep lock and an 80 MHz APB-frequency floor while the bus is active. Poll every two seconds with a five-second release grace for brief SOF gaps. A long-silent or unplugged bus permits battery standby again. Host suspend/replug behavior remains a hardware acceptance item; the cause of the earlier isolated disconnect is unconfirmed.

- Avoid repeated clipping at recording start by retaining ES8311 bias/filter state during standby and pausing I2S/DMA instead of fully restarting the codec. Resume fresh DMA and prime one partial I2S slot word (62.5 us at 16 kHz) before returning the full PCM frame, preventing a startup spike from seeding ADPCM. Pause/resume failures retain necessary power locks and support retry instead of aborting the firmware; retained analog current remains unmeasured.

- Reduced screen-off standby activity: pause idle I2S streams, wait for recording events, pause LVGL ticks/refresh/animations while off, and enable dynamic frequency scaling plus automatic light sleep with BLE modem sleep. ADC keys use 20 ms scanning; duplicate host states no longer restart the display timeout. Actual current savings and wake/audio behavior still require board measurements.

- Added the two-second Vokie startup sound at moderate volume. It plays once per boot on the audio worker, yields to voice capture, and mutes and clears startup microphone samples before recording.

- Keep the status screen in OFFLINE until Vokie completes the BLE handshake; DOWN and OK no longer change an unconnected device to READY.
- Placed VOICE/SEND/UNDO close to the right edge with subtle leader lines to their keys. Each right-side key reveals only its matching label and line. Single hints share the middle SEND position, with a compact one-row background and a line from that position to the corresponding physical key; a new key replaces the previous selection. Startup retains the original three label positions and guide paths, shows all three for three seconds, then fades them out. The hardware power button has no application press event.
- Placed the voice state and supporting text above the logo, with the top of READY aligned to the upper key guide. Moved Vokie Power below the logo, with the title's bottom aligned to the lower key guide. The logo's visual center aligns with the SEND row, and all main content remains horizontally centered.
- Added a subdued gray (`#646C78`) battery icon and SOC percentage in the top-right corner, refreshed every 30 seconds and always visible while the screen is lit. Hints selected by a physical key remain visible during recording/processing and fade out after the three-second idle hint timeout. Startup guidance expires after three seconds even if the host becomes active. Status changes and battery refreshes do not reveal the hints. Battery refreshes preserve screen dimming and sleep. The title uses 22 px Barlow Condensed Bold, and the redundant status dot is removed. Readings at or below 20% appear red; invalid SOC falls back to measured voltage, and unavailable readings show `--%`.
- Initialized the CW2017 with the official stock 520 mAh profile from FoloToy PR #38 to restore valid SOC on unconfigured gauges, with readback verification, bounded readiness checks, and no redundant profile writes.

- Added the standalone AI Passport Vokie Plugin alongside the firmware for
  import into compatible Vokie builds and custom desktop-integration development;
  documented the current built-in Vokie connection as the default path.
- Replaced the hardware-demo menu with the Vokie AI Passport voice firmware: a documented BLE V1 peripheral, 16 kHz mono IMA ADPCM transport, physical PTT/edit controls, host-driven status UI, and three-stage backlight power saving.
- Added a fork-specific project README, BLE protocol reference, third-party notices, and separate Vokie brand-asset terms for public distribution.
- Removed the inherited upstream-sync workflow from this standalone derivative; downstream forks update from the public repository through an explicit reviewed merge.

- Reorganized the documentation by function area with a dual entry point: the root `AGENTS.md` is now a thin router (hard constraints + task routing only) and the detailed AI workflow lives in `docs/development/ai-guide.md`; `agent-guide.md` was folded in. `docs/development/` gained a second level (`engineering/`, `ci/`, `release/`), and the `plays/` application archive and `experiences/` moved into a `docs/reference/` area with a dedicated README. Removed `docs/software-design/` (empty scaffold); folded the three `assets/{fonts,images,music}/README` leaves into the `assets/` README; flattened the six `project-completion` sub-documents into a single file; and unified each directory to a single README, eliminating every `INDEX` file and a duplicated experience index. All cross-references and bibliographic links were updated; no content was dropped.

- Made mini-program BLE install compatibility a template-level invariant: fixed
  protected `cardid`/Recovery partitions, retained the five-second UP-key
  Recovery boot hook, and added CI validation for merged-image structure,
  partition MD5/ranges, the 3 MB app limit, and protected payload exclusion.
- Documented a release-title convention for multi-app releases: name tags as `v<version>-<app-name>` (e.g. `v0.1.0-voice-keychain`) so the release title carries the version and the app, and confirm the title after the release is published so a release list is scannable by app.
- Added a post-release follow-up workflow: an `issue-suggestions` skill for filing user feedback as issues against the upstream project, an `experience-pr` skill for submitting reusable development experience as a documentation PR, a `docs/experiences/` directory for per-entry experience files, and supporting `project-completion`, `file-issues`, and experience-index documents.
- Simplified the tracked repository root: moved GitHub-recognized community documents into `.github/`, moved the changelog into `docs/`, updated every reference, and added a root-document allowlist to repository checks.
- Repository-wide language policy: every maintained Markdown default `.md` file is English, Simplified Chinese uses a paired `.zh_CN.md`, and both provide language switches. Static checks reject missing peers, missing switches, and Chinese prose in English defaults.
- Phase one of the AI development workflow: streamlined task-based context routing, unified local/CI validation, added PR checks and a template, and committed the dependency lock for reproducible builds.
- PR review fixes: pinned GitHub Actions to full commit SHAs, split build/release jobs by least privilege, disabled persisted sync checkout credentials, added Feature Request and Usage Question forms, clarified private security-report fallback, and corrected stale README, CI-trigger, and branch descriptions.
- Changed commit titles, PR titles, and PR bodies from Chinese-default to English; updated the Chinese punctuation rule so it no longer applies to PR descriptions.
- Reworked `build-firmware.yml` to pass `SDKCONFIG_DEFAULTS=sdkconfig.defaults`, enable `partitions.csv`, preserve the 8 MB image header, merge a flashable `FoloToy-AI-Passport-full.bin`, publish only that artifact, and use Actions cache v5.
- Integrated upstream PR #6 to resolve PR #4 conflicts: Wi-Fi, Bluetooth LE, radio lifecycle, and low-power demos; a 3 MB factory partition; build/menu/configuration updates; hardware-guide coverage; and bilingual capability tables.
- Defined English imperative Conventional Commit formatting for both commits and PR titles.
- Removed stale sync-workflow template comments and generalized an irrelevant Redis TTL rule to cache components.
- Added Chinese punctuation, credential safety, and recoverable file-deletion conventions.
- Expanded source-comment requirements for functions, state, ownership, concurrency, timing, registers, and magic values.
- Removed AI execution instructions from product READMEs so they remain human-facing product and repository overviews.
- Added `docs/development/agent-guide.md` as the focused AI workflow guide.
- Updated `AGENTS.md`, `docs/INDEX.md`, and the development index for the agent guide.
- Documented why the root README path is reserved for fork owners and how GitHub README precedence supports it.
- Created `main-update` from the upstream-aligned baseline and combined the repository-structure, firmware-CI, and upstream-sync work.
- Corrected the merged documentation index, workflow path, project tree, and CI references.
- Moved CI documentation from software design to `docs/development/`.
- Moved fork-only documentation assets from `assets/docs/` to `docs/assets/`.
- Moved the upstream English/Chinese project READMEs under `docs/` and renamed the documentation catalog to `docs/INDEX.md`.
- Initialized `AGENTS.md`, `CLAUDE.md`, and `CHANGELOG.md`.
- Standardized the initial project README language filenames.
- Added the `docs/`, `assets/`, and `skills/` directory structure.
- Moved the upstream hardware guide into `docs/hardware-design/`.
- Standardized subdirectory README capitalization and introduced fork conventions.
- Allowed fork-owned root README and supplemental documentation content on fork `main`.
- Added and documented the fork-only supplemental-document directory.
- Moved the build CI document to its dedicated CI branch before consolidation.
- Documented clean-`main` reasons, the direct-development exception, and Actions enablement for forks.
- Split the original agent rules into contribution, development, and fork documents with a compact root index.
- Updated software-design and project README references for the new documentation structure.
- Added the documentation catalog and task-triggered routing based on the earlier repository model.
- Added bilingual contribution, code-of-conduct, security, and support documents tailored to this ESP-IDF and fork workflow.
