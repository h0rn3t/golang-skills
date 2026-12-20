import { expect, mock, test } from "bun:test"
import { mkdtempSync, writeFileSync, readdirSync, readFileSync, rmSync } from "node:fs"
import { tmpdir } from "node:os"
import { join } from "node:path"

mock.module("@opencode/plugin", () => ({ Plugin: { define: (plugin: unknown) => plugin } }))

test("OpenCode forwards blocks, contract reminders and one package receipt per patch", async () => {
  const cwd = mkdtempSync(join(tmpdir(), "opencode-hooks-"))
  const data = mkdtempSync(join(tmpdir(), "opencode-state-"))
  const log = join(data, "events")
  Object.assign(process.env, {
    CLAUDE_PLUGIN_DATA: data, PLUGIN_ROOT: "", CLAUDE_PLUGIN_ROOT: "",
    GOLANG_SKILLS_AB_EVENTS: log, GOLANG_SKILLS_ROUTING_GATE: "on",
    GOLANG_SKILLS_VERIFICATION_GATE: "on", GOLANG_SKILLS_USAGE_LOG: "off",
  })
  try {
    const plugin = (await import("../../hooks/opencode/golang-skills")).default
    const callbacks: Record<string, Function> = {}
    const hooks = { hook: (name: string, fn: Function) => { callbacks[name] = fn } }
    await plugin.setup({ location: { directory: cwd }, tool: hooks, session: hooks })
    const sessionID = "session_a"
    writeFileSync(join(cwd, "go.mod"), "module example.org/check\n\ngo 1.27\n")
    writeFileSync(join(cwd, "a.go"), "package p\n")
    writeFileSync(join(cwd, "b.go"), "package p\n")
    await callbacks.prompt({ sessionID, prompt: "Implement the Go package in ./" })
    const after = async (tool: string, input: unknown) => {
      const result = { content: [] }
      await callbacks["execute.after"]({ sessionID, tool, input, result, status: "completed" })
      return JSON.stringify(result.content)
    }
    expect(await after("read", { path: "a.go" })).toContain("contract case")
    expect(await after("read", { path: "a.go" })).toBe("[]")
    const input = { patchText: "*** Begin Patch\n*** Update File: a.go\n*** Update File: b.go\n*** End Patch" }
    const before = () => callbacks["execute.before"]({ sessionID, tool: "apply_patch", input })
    await expect(before()).rejects.toThrow("routing gate")
    for (const id of ["go-code", "go-style-core", "go-testing", "go-linting"]) await after("skill", { id })
    await before()
    writeFileSync(join(cwd, "a.go"), 'package p\n\nimport "os"\n\nfunc cleanup() { os.Remove("tmp") }\n')
    const result = await after("apply_patch", input)
    expect(result).toContain("--gate")
    expect(result).toContain("a.go:")
    await expect(callbacks["execute.before"]({ sessionID, tool: "execute", input: { command: "go test ./..." } })).rejects.toThrow("verification gate")
    expect(readdirSync(join(data, "checks"))).toHaveLength(1)
    const context = async () => {
      const system = []
      await callbacks.context({ sessionID, system })
      return JSON.stringify(system)
    }
    expect(await context()).toContain("contract tests unless excluded")
    expect(await context()).toContain("Edit checks needing attention")
    const prior = readdirSync(join(data, "checks"))[0]
    writeFileSync(join(cwd, "a.go"), "package p\n")
    const testFile = join(cwd, "a_test.go")
    writeFileSync(testFile, 'package p\n\nimport "testing"\n\nfunc TestValue(t *testing.T) {}\n')
    await after("edit", {path: "a.go"})
    await after("write", {path: testFile})
    await after("edit", {path: "b.go"})
    await context()
    const runs = readdirSync(join(data, "checks"))
    expect(runs).toHaveLength(2)
    const run = join(data, "checks", runs.find(name => name !== prior)!)
    const checker = join(import.meta.dir, "../../hooks/go-check-receipt.sh")
    const confirm = Bun.spawnSync(["bash", checker, "--finish", run, cwd], { env: { ...process.env } })
    if (confirm.exitCode !== 0) throw new Error(confirm.stdout.toString() + confirm.stderr.toString())
    expect(await context()).not.toContain("Edit checks needing attention")
    rmSync(testFile)
    expect(await context()).toContain("A Go test disappeared")
    expect(await context()).not.toContain("A Go test disappeared")
    expect(await context()).toContain("Edit checks needing attention")
    const events = readFileSync(log, "utf8")
    expect(events).toContain("route-block")
    expect(events).toContain("verify-block")
    expect(events).toContain("context")
    expect(events).not.toContain("a.go")
  } finally {
    rmSync(cwd, { recursive: true })
    rmSync(data, { recursive: true })
  }
}, 120000)
