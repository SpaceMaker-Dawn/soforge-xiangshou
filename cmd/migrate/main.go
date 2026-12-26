// Command migrate applies the SQL scripts in migrations/ against the configured database and
// keeps schema_migrations as the single source of truth for what has run.
//
// GC_CONFIG_DIR=config go run ./cmd/migrate status
// GC_CONFIG_DIR=config go run ./cmd/migrate up [target]
// GC_CONFIG_DIR=config go run ./cmd/migrate down <count>
// GC_CONFIG_DIR=config go run ./cmd/migrate baseline <target>   # 既有库认领，不执行 SQL
// GC_CONFIG_DIR=config go run ./cmd/migrate resolve <version> <applied|absent>
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"strconv"
	"time"

	"guard-care/internal/bootstrap"
	"guard-care/internal/shared/migrate"
)

func main() {
	dir := flag.String("dir", "migrations", "directory holding NNNNNN_name.up.sql / .down.sql")
	flag.Usage = func() {
		fmt.Fprint(os.Stderr, `usage: migrate [-dir migrations] <command> [args]

commands:
  status                       每个版本的应用状态、落后份数、阻塞问题
  up [target]                  按版本号升序应用待执行脚本（target 缺省＝最新一份）
  down <count>                 逆序回退最近 count 份由本工具执行过的脚本
  baseline <target>            让既有库认领 <= target 的脚本（只写版本记录，不执行 SQL）
  resolve <version> <state>    state=applied 清除 dirty 标记，state=absent 删除该版本记录
`)
	}
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		os.Exit(2)
	}

	cfg, err := bootstrap.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	_, sqlDB, err := bootstrap.OpenDatabase(cfg)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer sqlDB.Close()

	runner, err := migrate.New(*dir, sqlDB)
	if err != nil {
		log.Fatalf("discover %s: %v", *dir, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	switch args[0] {
	case "status":
		os.Exit(runStatus(ctx, runner))
	case "up":
		target, err := optionalVersion(args, 1)
		if err != nil {
			log.Fatalf("up: %v", err)
		}
		steps, runErr := runner.Up(ctx, target)
		printSteps(steps)
		if runErr != nil {
			log.Fatalf("up: %v", runErr)
		}
		_ = runStatus(ctx, runner)
	case "down":
		if len(args) < 2 {
			log.Fatalf("down needs a step count")
		}
		count, err := strconv.Atoi(args[1])
		if err != nil || count <= 0 {
			log.Fatalf("down: count must be a positive integer")
		}
		steps, runErr := runner.Down(ctx, count)
		printSteps(steps)
		if runErr != nil {
			log.Fatalf("down: %v", runErr)
		}
		_ = runStatus(ctx, runner)
	case "baseline":
		if len(args) < 2 {
			log.Fatalf("baseline needs a target version")
		}
		target, err := parseVersion(args[1])
		if err != nil {
			log.Fatalf("baseline: %v", err)
		}
		steps, runErr := runner.Baseline(ctx, target)
		printSteps(steps)
		if runErr != nil {
			log.Fatalf("baseline: %v", runErr)
		}
		fmt.Println("注意：baseline 只写版本记录，未执行任何 SQL；库内实际结构未被本工具验证。")
		_ = runStatus(ctx, runner)
	case "resolve":
		if len(args) < 3 {
			log.Fatalf("resolve needs <version> <applied|absent>")
		}
		version, err := parseVersion(args[1])
		if err != nil {
			log.Fatalf("resolve: %v", err)
		}
		if err := runner.Resolve(ctx, version, args[2]); err != nil {
			log.Fatalf("resolve: %v", err)
		}
		fmt.Printf("resolved %06d as %s\n", version, args[2])
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func runStatus(ctx context.Context, runner *migrate.Runner) int {
	rep, err := runner.ReadStatus(ctx, 0)
	if err != nil {
		log.Fatalf("status: %v", err)
	}
	if rep.VersionTableMissing {
		fmt.Printf("版本表 %s 不存在：本库从未由 cmd/migrate 记录过迁移\n", migrate.Table)
	}
	fmt.Printf("%-8s  %-28s  %-8s  %-19s  %-9s  %s\n", "VERSION", "NAME", "STATE", "APPLIED_AT", "MODE", "CHECKSUM")
	recorded := map[int64]migrate.Applied{}
	for _, row := range rep.Rows {
		recorded[row.Version] = row
	}
	for _, f := range rep.Files {
		row, ok := recorded[f.Version]
		if !ok {
			fmt.Printf("%06d    %-28s  %-8s  %-19s  %-9s  %s\n", f.Version, f.Name, "pending", "-", "-", short(f.UpHash))
			continue
		}
		state := "applied"
		if row.Dirty {
			state = "dirty"
		}
		drift := ""
		if row.Checksum != f.UpHash {
			drift = "  <- 文件已改动 (记录 " + short(row.Checksum) + ")"
		}
		if row.Name != f.Name {
			drift += "  <- 名称漂移 (记录 " + row.Name + ")"
		}
		fmt.Printf("%06d    %-28s  %-8s  %-19s  %-9s  %s%s\n", f.Version, f.Name, state,
			formatMillis(row.AppliedAt), row.Mode, short(f.UpHash), drift)
	}
	fmt.Printf("脚本 %d 份（HEAD=%06d），库内记录 %d 份（最新已应用=%06d）\n",
		len(rep.Files), rep.Head, len(rep.Rows), rep.AppliedHead)
	switch {
	case rep.Lag == 0 && rep.VersionTableMissing:
		fmt.Println("库落后 0 份（无版本记录，说明结构来自本工具之外，未经验证）")
	case rep.Lag == 0:
		fmt.Println("库落后 0 份：已是最新")
	default:
		fmt.Printf("库落后 %d 份：%s\n", rep.Lag, pendingList(rep.Pending))
	}
	for _, issue := range rep.Issues {
		fmt.Printf("阻塞 %s\n", issue.Error())
	}
	if len(rep.Issues) > 0 {
		return 1
	}
	return 0
}

func pendingList(pending []migrate.Migration) string {
	out := ""
	for i, f := range pending {
		if i > 0 {
			out += ", "
		}
		out += fmt.Sprintf("%06d_%s", f.Version, f.Name)
	}
	return out
}

func printSteps(steps []migrate.Step) {
	for _, s := range steps {
		extra := ""
		if s.Mode == migrate.ModeBaseline {
			extra = " mode=baseline (未执行 SQL)"
		}
		fmt.Printf("%06d    %-28s  %-4s  %2d statements  %8s%s\n",
			s.Version, s.Name, s.Direction, s.Statements, s.Elapsed.Round(time.Millisecond), extra)
	}
}

func optionalVersion(args []string, idx int) (int64, error) {
	if len(args) <= idx {
		return 0, nil
	}
	return parseVersion(args[idx])
}

func parseVersion(raw string) (int64, error) {
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%q is not a version number", raw)
	}
	if v <= 0 {
		return 0, fmt.Errorf("version must be greater than 0")
	}
	return v, nil
}

func formatMillis(ms int64) string {
	if ms <= 0 {
		return "-"
	}
	return time.UnixMilli(ms).Format("2006-01-02 15:04:05")
}

func short(hash string) string {
	if len(hash) <= 10 {
		return hash
	}
	return hash[:10]
}
