// Package live is the contract test against the real API: `make live`,
// never part of `make ci` and never run on every push. Its tests are
// behind the build tag live, so `go test ./...` sends no request.
//
// It says whether the recordings the fake server answers with still
// hold: it compares the shape of each answer scripts/record.sh just
// recorded with the committed one, and checks that every built-in
// example still validates with nothing to warn about. CHARTSHOT_URL
// points it at a dev server.
package live
