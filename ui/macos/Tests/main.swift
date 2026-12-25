// main.swift - runs every suite and reports the totals. test.sh compiles this
// file together with Sources/Core and the other Tests files; add a line here
// (and an @_cdecl-free run<Thing>Tests function) for each new suite.

import Foundation

runWorkflowTests()
runModelTests()
runRuntimePathsTests()
runDaemonStateTests()
runClientTests()
runWorkflowActionsTests()
runPollerTests()
runPanelViewTests()
runTerminalFocusTests()
runItermTextTests()
runLaunchOptionsTests()
runStatusGlyphTests()
runDiagnosticsTests()
runNotificationTextTests()
runNotificationSwitchTests()
runLoginItemTests()

let result = summary()
print("\(result.tests) tests, \(result.failures) failures")
exit(result.failures == 0 ? 0 : 1)
