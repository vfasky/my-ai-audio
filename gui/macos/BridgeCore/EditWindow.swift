import Foundation

/// Pure-value helper that locates an inserted dictation inside a text field's
/// post-paste value and later slices out the edited region while stripping
/// pre-existing surrounding document text.
public struct EditWindow: Equatable {
  public let inserted: String
  public let prefix: String
  public let suffix: String

  public static let maxDocumentCharacters = 32_768
  public static let maxAnchorCharacters = 96

  public init?(inserted: String, postPasteValue: String, cursorUTF16End: Int? = nil) {
    let normInserted = Self.normalizeNewlines(inserted)
    let normValue = Self.normalizeNewlines(postPasteValue)
    guard !normInserted.isEmpty, !normValue.isEmpty,
      normValue.count <= Self.maxDocumentCharacters
    else {
      return nil
    }
    guard let range = Self.locate(normInserted, in: normValue, cursorUTF16End: cursorUTF16End)
    else {
      if normValue.count <= normInserted.count + 32 {
        self.inserted = normInserted
        self.prefix = ""
        self.suffix = ""
        return
      }
      return nil
    }
    self.inserted = normInserted
    let before = normValue[..<range.lowerBound]
    let after = normValue[range.upperBound...]
    self.prefix = String(before.suffix(Self.maxAnchorCharacters))
    self.suffix = String(after.prefix(Self.maxAnchorCharacters))
  }

  /// Extracts the edited region corresponding to `inserted` from `currentValue`,
  /// returning nil when nothing changed or when the edit cannot be bounded safely.
  public func extract(from currentValue: String) -> String? {
    let current = Self.normalizeNewlines(currentValue)
    guard !current.isEmpty, current.count <= Self.maxDocumentCharacters else { return nil }

    var start = current.startIndex
    if !prefix.isEmpty {
      if let r = current.range(of: prefix) {
        start = r.upperBound
      } else {
        let common = Self.commonPrefixLength(current, prefix)
        start = current.index(current.startIndex, offsetBy: common)
      }
    }

    var end = current.endIndex
    if !suffix.isEmpty, start < end {
      let tail = current[start...]
      if let r = tail.range(of: suffix, options: .backwards) {
        end = r.lowerBound
      } else {
        let common = Self.commonSuffixLength(String(tail), suffix)
        if common > 0 {
          end = current.index(current.endIndex, offsetBy: -common)
        }
      }
    }

    guard start <= end else { return nil }
    let sliced = String(current[start..<end])
    if sliced == inserted || sliced.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty {
      return nil
    }
    let maxLen = max(inserted.count * 3 + 128, 512)
    if sliced.count > maxLen {
      return String(sliced.prefix(maxLen))
    }
    return sliced
  }

  private static func normalizeNewlines(_ s: String) -> String {
    s.replacingOccurrences(of: "\r\n", with: "\n").replacingOccurrences(of: "\r", with: "\n")
  }

  private static func locate(
    _ needle: String, in haystack: String, cursorUTF16End: Int?
  ) -> Range<String.Index>? {
    var matches: [Range<String.Index>] = []
    var searchStart = haystack.startIndex
    while searchStart < haystack.endIndex,
      let r = haystack.range(of: needle, range: searchStart..<haystack.endIndex)
    {
      matches.append(r)
      searchStart = haystack.index(after: r.lowerBound)
    }
    guard !matches.isEmpty else { return nil }
    guard let cursorUTF16End, matches.count > 1 else {
      return matches.last
    }
    return matches.min(by: { a, b in
      let endA = haystack.utf16.distance(
        from: haystack.utf16.startIndex, to: a.upperBound.samePosition(in: haystack.utf16) ?? haystack.utf16.endIndex)
      let endB = haystack.utf16.distance(
        from: haystack.utf16.startIndex, to: b.upperBound.samePosition(in: haystack.utf16) ?? haystack.utf16.endIndex)
      return abs(endA - cursorUTF16End) < abs(endB - cursorUTF16End)
    })
  }

  private static func commonPrefixLength(_ a: String, _ b: String) -> Int {
    var count = 0
    var ia = a.startIndex
    var ib = b.startIndex
    while ia < a.endIndex, ib < b.endIndex, a[ia] == b[ib] {
      count += 1
      ia = a.index(after: ia)
      ib = b.index(after: ib)
    }
    return count
  }

  private static func commonSuffixLength(_ a: String, _ b: String) -> Int {
    var count = 0
    var ia = a.endIndex
    var ib = b.endIndex
    while ia > a.startIndex, ib > b.startIndex {
      let pa = a.index(before: ia)
      let pb = b.index(before: ib)
      guard a[pa] == b[pb] else { break }
      count += 1
      ia = pa
      ib = pb
    }
    return count
  }
}
