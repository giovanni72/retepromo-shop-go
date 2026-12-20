#!/usr/bin/env bash
# Synthetic payments only. The transfer harness creates temporary PostgreSQL instances.
set -euo pipefail
cd "$(dirname "$0")/.."
go test -count=1 -v ./tests/feature -run '^(TestCheckoutOrderRechecksTotalAndCommitsOnlyOnce|TestOnlineCheckoutReconcilesVerifiedPaymentsAndReleasesExpiredStock|TestCheckoutKeepsAttemptsAndEventsOwnedBySelectedProvider|TestCatalogSourceImportResumesAndDeduplicatesUsingSourceReceipts|TestCatalogImportReviewsNormalizedVariantsAndNeverOverwrites)$'
bash scripts/test-transfer.sh
