// RFC3339.swift - parsing the daemon's timestamps.
//
// JSONDecoder's .iso8601 cannot read them: Go marshals local times, so they
// carry numeric offsets (+02:00, -05:30) and one to nine fraction digits.

import Foundation

enum RFC3339 {
	private static let formatter: DateFormatter = {
		let f = DateFormatter()
		f.locale = Locale(identifier: "en_US_POSIX")
		f.timeZone = TimeZone(secondsFromGMT: 0)
		f.dateFormat = "yyyy-MM-dd'T'HH:mm:ssXXXXX"
		return f
	}()

	/// parse returns nil for an unparseable value and for Go's zero time
	/// (0001-01-01T00:00:00Z), which every caller treats as "no timestamp".
	static func parse(_ raw: String) -> Date? {
		let text = raw.trimmingCharacters(in: .whitespacesAndNewlines)
		guard !text.isEmpty else { return nil }

		// Take the fraction out before parsing: DateFormatter's SSS wants a
		// fixed digit count, and the daemon emits anything from 1 to 9.
		var base = text
		var fraction = 0.0
		if let dot = text.firstIndex(of: ".") {
			var i = text.index(after: dot)
			var digits = ""
			while i < text.endIndex, text[i].isNumber {
				digits.append(text[i])
				i = text.index(after: i)
			}
			fraction = Double("0." + digits) ?? 0
			base = String(text[text.startIndex..<dot]) + String(text[i...])
		}
		// XXXXX accepts a numeric offset; turn a trailing Z into +00:00 so it
		// does not depend on the pattern's ISO8601 leniency.
		if base.hasSuffix("Z") {
			base = String(base.dropLast()) + "+00:00"
		}
		guard let date = formatter.date(from: base) else { return nil }

		// 0001-01-01T00:00:00Z is Go's zero time.Time: "never observed".
		if Calendar(identifier: .gregorian).component(.year, from: date) <= 1 { return nil }
		return date.addingTimeInterval(fraction)
	}
}
