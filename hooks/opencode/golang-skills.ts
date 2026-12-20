// golang-skills for opencode v2: forwards plugin events to the Go hook helper
// (`go-hook-helper.sh opencode`, hooks/helper/opencode.go), which runs the
// same hooks Claude Code runs from hooks/hooks.json. The policy lives there;
// this file only moves events and answers.
//
// Install: symlink this file into ~/.config/opencode/plugins/ (or a project's
// .opencode/plugins/); set GOLANG_SKILLS_ROOT when it is copied instead.
import { Plugin } from "@opencode/plugin"
import { spawn } from "node:child_process"
import { appendFileSync, realpathSync } from "node:fs"
import { dirname, join } from "node:path"
import { fileURLToPath } from "node:url"

const root = process.env.GOLANG_SKILLS_ROOT ?? join(dirname(realpathSync(fileURLToPath(import.meta.url))), "..", "..")

// abrun supplies a private file per invocation. Never persist paths,
// prompts, command text or diagnostics in the event stream.
function record(category: string) {
  const file = process.env.GOLANG_SKILLS_AB_EVENTS
  if (!file) return
  try {
    appendFileSync(file, category + "\n", { mode: 0o600 })
  } catch {
    // Observation must not block work.
  }
}

type Reply = { handled?: boolean; routeBlock?: boolean; goEdit?: boolean; pending?: string[]; block?: string; context?: string }
type Text = { type: "text"; text: string }

// helper never fails the session: no Go, a failed build or a timeout reads as
// an empty answer, the way Claude Code treats a hook that errors.
function helper(event: Record<string, unknown>): Promise<Reply> {
  return new Promise((resolve) => {
    const child = spawn("bash", [join(root, "hooks", "go-hook-helper.sh"), "opencode"], {
      env: { ...process.env, GOLANG_SKILLS_HOOK_ROOT: root },
      stdio: ["pipe", "pipe", "ignore"],
    })
    let out = ""
    child.stdin.on("error", () => resolve({}))
    child.stdout.on("data", (chunk) => (out += chunk))
    child.on("error", () => resolve({}))
    child.on("close", () => {
      try {
        const reply = JSON.parse(out || "{}")
        record(reply.handled ? String(event.event) : "unavailable")
        resolve(reply)
      } catch {
        resolve({})
      }
    })
    child.stdin.end(JSON.stringify(event))
  })
}

// promptText reads the user's text from a session.prompt event, whose prompt
// is a string, a part, or a list of parts.
function promptText(prompt: unknown): string {
  if (typeof prompt === "string") return prompt
  const parts = Array.isArray(prompt) ? prompt : [prompt]
  return parts
    .map((p: any) => (typeof p === "string" ? p : typeof p?.text === "string" ? p.text : ""))
    .filter(Boolean)
    .join("\n")
}

export default Plugin.define({
  id: "golang-skills",
  setup: async (ctx: any) => {
    const cwd: string = ctx.location?.directory ?? process.cwd()
    const started = new Map<string, Promise<Reply>>()
    const prompted = new Map<string, string>()

    const pending = new Map<string, Set<string>>()

    // SessionStart has no opencode event: the first model request of a
    // session runs it, and its text and the latest prompt note ride in the
    // system prompt of every request in that session.
    await ctx.session.hook("context", async (e: any) => {
      if (!started.has(e.sessionID)) started.set(e.sessionID, helper({ event: "start", session_id: e.sessionID, cwd }))
      const notes = [(await started.get(e.sessionID))?.context, prompted.get(e.sessionID)].filter(Boolean) as string[]
      if (!Array.isArray(e.system)) return
      const gaps = pending.get(e.sessionID)
      if (gaps) {
        pending.delete(e.sessionID)
        const missing = gaps.size ? "Edit checks needing attention: " + [...gaps].join(", ") + ". " : ""
        notes.push(missing + "Before finishing, verify the latest edits in each package. Reuse only matching receipt credits. " +
          "Complete missing formatting, build, tests, vet and lint checks. Fix new findings and report skipped checks.")
      }
      for (const text of notes) {
        if (!e.system.some((p: Text) => p?.text === text)) e.system.push({ type: "text", text })
      }
    })

    await ctx.session.hook("prompt", async (e: any) => {
      const r = await helper({ event: "prompt", session_id: e.sessionID, cwd, prompt: promptText(e.prompt) })
      if (r.context) prompted.set(e.sessionID, r.context)
      else prompted.delete(e.sessionID)
    })

    await ctx.tool.hook("execute.before", async (e: any) => {
      if (!["edit", "write", "multiedit", "apply_patch", "shell", "bash", "execute"].includes(e.tool)) return
      const r = await helper({ event: "before", session_id: e.sessionID, cwd, tool: e.tool, tool_input: e.input })
      if (r.block) {
        record(r.routeBlock ? "route-block" : "verify-block")
        throw new Error(r.block)
      }
    })

    await ctx.tool.hook("execute.after", async (e: any) => {
      if (e.status !== "completed") return
      const shell = ["shell", "bash", "execute"].includes(e.tool)
      if (shell ? !e.input?.command?.includes?.("<<") : !["edit", "write", "multiedit", "apply_patch", "skill", "read"].includes(e.tool)) return
      const r = await helper({ event: "after", session_id: e.sessionID, cwd, tool: e.tool, tool_input: e.input })
      if (r.goEdit) {
        if (shell) record("shell-go")
        const gaps = pending.get(e.sessionID) ?? new Set<string>()
        for (const check of r.pending ?? []) gaps.add(check)
        pending.set(e.sessionID, gaps)
      }
      if (r.context && Array.isArray(e.result?.content)) {
        e.result.content.push({ type: "text", text: r.context })
        record("context")
      }
    })
  },
})
