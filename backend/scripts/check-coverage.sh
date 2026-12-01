#!/usr/bin/env bash
# 覆盖率门禁：覆盖全部业务域（./internal/...）。
#
# 规则：
#   1) 核心包保持 80% 绝对阈值（ABS_GATES）；
#   2) 其余包按 scripts/coverage-baseline.txt 的基线做回归门禁：
#      覆盖率不得低于「基线 - 3 个百分点」，删测试/加逻辑不补测试都会触发失败；
#   3) 基线 ≥30% 的包若完全没有出现在覆盖率 profile 中（测试被整文件删除或包被移除），
#      直接判失败，避免「删掉测试 → 无数据 → 跳过」的绕过；
#   4) 豁免项在 EXEMPT 中逐条写明理由，仅跳过阈值判定，仍会打印实际覆盖率。
#
# 环境变量：
#   COVER_FILE     覆盖率文件路径（默认 coverage.out）
#   COVERAGE_PKGS  被测包范围（默认 ./internal/...，本地可用小范围调试）
#   SKIP_TEST=1    复用已有覆盖率文件，不重新跑测试
#   PYTHON_BIN     Python 解释器（默认 python3，本地 Windows 可设为 python）
set -euo pipefail
cd "$(dirname "$0")/.."

COVER_FILE="${COVER_FILE:-coverage.out}"
PKGS="${COVERAGE_PKGS:-./internal/...}"
PYTHON_BIN="${PYTHON_BIN:-python3}"
# 只有跑全量业务域时才追溯「基线存在但 profile 缺失」的包，局部调试不追溯。
if [ "${PKGS}" = "./internal/..." ]; then
  COVERAGE_FULL=1
else
  COVERAGE_FULL=0
fi
export COVERAGE_FULL

if [ "${SKIP_TEST:-0}" != "1" ]; then
  echo "=== running tests with coverage (${PKGS}) ==="
  go test -count=1 -coverprofile="$COVER_FILE" ${PKGS}
fi

echo
echo "=== go tool cover (total of profiled packages) ==="
go tool cover -func="$COVER_FILE" | tail -1

"$PYTHON_BIN" - "$COVER_FILE" <<'PY'
import collections
import os
import sys

path = sys.argv[1]
BASE_FILE = os.path.join("scripts", "coverage-baseline.txt")
TOLERANCE = 3.0  # 允许的基线漂移（百分点）

# 核心包绝对阈值：与原有门禁保持一致，并纳入当前已稳定在 80% 以上的关键业务包。
ABS_GATES = {
    "github.com/Yogdunana/StarByte/backend/internal/auth/repo",
    "github.com/Yogdunana/StarByte/backend/internal/rbac",
    "github.com/Yogdunana/StarByte/backend/internal/rbac/model",
    "github.com/Yogdunana/StarByte/backend/internal/export/service",
    "github.com/Yogdunana/StarByte/backend/internal/scheduler/service",
    "github.com/Yogdunana/StarByte/backend/internal/scheduler/handler",
    "github.com/Yogdunana/StarByte/backend/internal/monitor/service",
    "github.com/Yogdunana/StarByte/backend/internal/monitor/handler",
    "github.com/Yogdunana/StarByte/backend/internal/search/service",
    "github.com/Yogdunana/StarByte/backend/internal/search/handler",
    "github.com/Yogdunana/StarByte/backend/internal/stats/service",
    "github.com/Yogdunana/StarByte/backend/internal/stats/handler",
    "github.com/Yogdunana/StarByte/backend/internal/feature/service",
    "github.com/Yogdunana/StarByte/backend/internal/knowledge/handler",
    "github.com/Yogdunana/StarByte/backend/internal/cache/service",
}
if os.environ.get("TEST_DATABASE_REQUIRED") == "1":
    ABS_GATES.add("github.com/Yogdunana/StarByte/backend/internal/auth/service")

# 豁免：只跳过阈值判定，覆盖率仍打印。
EXEMPT_SUFFIX = {
    "/dto": "纯数据结构，无业务逻辑",
    "/model": "纯数据结构，无业务逻辑（rbac/model 例外，单独设 80% 闸）",
}


def exempt_reason(pkg):
    if pkg in ABS_GATES:
        return None
    for suffix, reason in EXEMPT_SUFFIX.items():
        if pkg.endswith(suffix):
            return reason
    if pkg.endswith("/pkg/testutil"):
        return "测试辅助包，不参与业务域门禁"
    return None


baseline = {}
if not os.path.exists(BASE_FILE):
    print(f"FAIL 基线文件缺失: {BASE_FILE}")
    sys.exit(1)
with open(BASE_FILE) as f:
    for line in f:
        line = line.strip()
        if not line or line.startswith("#"):
            continue
        name, pct = line.rsplit(None, 1)
        baseline[name] = float(pct)

pkgs = collections.defaultdict(lambda: [0, 0])
with open(path) as f:
    next(f, None)
    for line in f:
        line = line.strip()
        if not line:
            continue
        parts = line.rsplit(" ", 2)
        if len(parts) != 3:
            continue
        filepart, num_stmt, count = parts
        file_path = filepart.rsplit(":", 1)[0]
        if file_path.rsplit("/", 1)[-1].startswith("mock_"):
            continue
        pkg = file_path.rsplit("/", 1)[0]
        n = int(num_stmt)
        pkgs[pkg][1] += n
        if int(count) > 0:
            pkgs[pkg][0] += n

print()
print("=== per-package statement coverage ===")
for pkg in sorted(pkgs):
    cov, tot = pkgs[pkg]
    pct = 100.0 * cov / tot if tot else 0.0
    print(f"{pkg}: {pct:.1f}% ({cov}/{tot})")

print()
print("=== coverage gates ===")
fail = 0
seen = set()
for pkg in sorted(pkgs):
    cov, tot = pkgs[pkg]
    pct = 100.0 * cov / tot if tot else 0.0
    seen.add(pkg)
    reason = exempt_reason(pkg)
    if reason:
        print(f"SKIP {pkg} {pct:.1f}% -> {reason}")
        continue
    if pkg in ABS_GATES:
        if pct + 1e-9 < 80:
            print(f"FAIL {pkg} {pct:.1f}% < 80%")
            fail = 1
        else:
            print(f"OK   {pkg} {pct:.1f}% (>=80%)")
        continue
    if pkg not in baseline:
        print(f"FAIL {pkg} {pct:.1f}% -> 未登记基线，请在 scripts/coverage-baseline.txt 补充")
        fail = 1
        continue
    floor = max(0.0, baseline[pkg] - TOLERANCE)
    if pct + 1e-9 < floor:
        print(f"FAIL {pkg} {pct:.1f}% < 基线 {baseline[pkg]:.1f}% - {TOLERANCE:.0f}pt")
        fail = 1
    elif baseline[pkg] < 5:
        print(f"WARN {pkg} {pct:.1f}% (基线 {baseline[pkg]:.1f}%，列入待补测试清单)")
    else:
        print(f"OK   {pkg} {pct:.1f}% (基线 {baseline[pkg]:.1f}%)")

# 基线里有、profile 里完全没有的包：测试被整文件删除或包被移除。
for pkg, base in sorted(baseline.items()):
    if pkg in seen:
        continue
    if pkg in ABS_GATES or exempt_reason(pkg):
        continue
    if os.environ.get("COVERAGE_FULL") != "1":
        continue
    if base >= 30:
        print(f"FAIL {pkg} 未出现在覆盖率 profile（基线 {base:.1f}%，疑测试被删）")
        fail = 1
    else:
        print(f"SKIP {pkg} 未出现在覆盖率 profile（基线 {base:.1f}% < 30%，不追溯）")

sys.exit(fail)
PY
