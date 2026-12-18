local M = {}

function M.check()
  local health = vim.health
  health.start("runs")
  if vim.fn.has("nvim-0.11") == 0 then
    return health.error("Neovim 0.11 or newer is required")
  end

  local runs = require("runs")
  local ok, config = pcall(runs.config)
  if not ok then
    return health.error(tostring(config))
  end
  for key in pairs(config) do
    if key ~= "cmd" and key ~= "window" then
      health.warn(("Unknown field vim.g.runs.%s"):format(key), "See :help runs-config")
    end
  end

  local exe = runs.executable()
  if not exe then
    return health.error("runs executable not found", {
      config.cmd and "Correct vim.g.runs.cmd, which is " .. config.cmd or "Put runs on PATH or set vim.g.runs.cmd",
      "See :help runs-install",
    })
  end
  local version = vim.system({ exe, "--version" }, { text = true }):wait()
  if version.code ~= 0 then
    return health.error(exe .. " does not work: " .. vim.trim(version.stderr))
  end
  health.ok(("%s (%s)"):format(vim.trim(version.stdout), exe))

  local dap = runs.dap()
  if not dap then
    health.info("nvim-dap is not installed, so :Runs debug waits for another debugger")
  elseif dap.adapters.java then
    health.ok("nvim-dap attaches to :Runs debug with its java adapter")
  else
    health.warn("nvim-dap has no java adapter", {
      "nvim-jdtls adds it once the language server runs in a Java buffer",
      "See :help runs-debug",
    })
  end

  -- doctor is passive. It never runs project code.
  local doctor = vim.system({ exe, "doctor", "--json" }, { text = true }):wait()
  local decoded, report = pcall(vim.json.decode, doctor.stdout)
  if not decoded or not report.configurations then
    return health.warn("No project found in " .. vim.fn.getcwd())
  end
  health.info(("%d shared configurations in %s"):format(#report.configurations, report.root))
  for _, d in ipairs(report.diagnostics) do
    health.warn(vim.fn.strtrans(("%s: %s"):format(d.source or report.root, d.message)), d.hint)
  end
  health.info("Run `runs doctor` in a shell for build tools and blockers")
end

return M
