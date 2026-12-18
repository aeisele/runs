--- Neovim front end for the runs CLI. The CLI discovers, explains, confirms
--- and launches. This module only picks a configuration with vim.ui.select()
--- and gives the CLI a terminal. See :help runs.
local M = {}

---@class runs.Config
---@field cmd? string Absolute path of the runs executable, or its name on PATH.
---@field window? string Modifiers for the :new that opens a terminal.

---@class runs.Launch
---@field args string[] CLI arguments, starting with run or debug.
---@field cwd string
---@field buf integer
---@field job integer

---@class runs.Diagnostic
---@field severity string
---@field message string
---@field source? string
---@field hint? string
---@field ignorable? boolean

---@class runs.Configuration
---@field id string
---@field name string
---@field kind string
---@field type string
---@field status string
---@field diagnostics runs.Diagnostic[]

---@type runs.Launch?
local last

local windows = vim.fn.has("win32") == 1
local checkout = vim.fn.fnamemodify(debug.getinfo(1, "S").source:sub(2), ":p:h:h:h")

local function notify(message, level)
  vim.notify("runs: " .. message, level or vim.log.levels.ERROR)
end

---@return runs.Config
function M.config()
  local config = vim.g.runs or {}
  vim.validate("vim.g.runs", config, "table")
  vim.validate("vim.g.runs.cmd", config.cmd, "string", true)
  vim.validate("vim.g.runs.window", config.window, "string", true)
  return vim.tbl_extend("keep", config, { window = "botright" })
end

--- Whether a path names the same file from every directory. Neovim also calls
--- "~/bin" absolute, and "\bin" on Windows, but the system would look for them
--- below the current directory or on the current drive.
---@param path string
local function absolute(path)
  if windows then
    return path:find("^%a:[/\\]") ~= nil or path:find("^[/\\][/\\]") ~= nil
  end
  return vim.startswith(path, "/")
end

---@param path string
---@return string?
local function resolve(path)
  path = absolute(path) and vim.fn.exepath(path) or ""
  return path ~= "" and path or nil
end

--- Find the CLI: the configured one, one built in this checkout by a plugin
--- manager, or one on PATH. Search PATH here because the current directory can
--- be any repository: Windows would look there first, a relative entry leads there.
---@return string?
function M.executable()
  local name = M.config().cmd
  if name and name:find("[/\\]") then
    return resolve(vim.fs.normalize(name, { expand_env = false })) -- $PWD is relative too.
  end
  local dirs = vim.split(vim.env.PATH or "", windows and ";" or ":", { trimempty = true })
  if not name then
    name = windows and "runs.exe" or "runs"
    table.insert(dirs, 1, checkout)
  end
  for _, dir in ipairs(dirs) do
    -- vim.fs.joinpath() would break the \\server prefix of a Windows share.
    local path = absolute(dir) and resolve(dir .. "/" .. name)
    if path then
      return path
    end
  end
end

---@return string?
local function executable()
  local exe = M.executable()
  if not exe then
    notify("executable not found. See :checkhealth runs")
  end
  return exe
end

---@param launch runs.Launch?
local function running(launch)
  return launch ~= nil and vim.fn.jobwait({ launch.job }, 0)[1] == -1
end

--- Run the CLI in a new terminal buffer.
---@param args string[]
---@param cwd string
---@param mods string Command modifiers such as "vertical", or "".
---@param previous runs.Launch? Replace its output once it is over, like :make.
---@param on_stdout fun(job: integer, data: string[])?
---@return integer? buf
---@return integer? job
local function terminal(args, cwd, mods, previous, on_stdout)
  local exe = executable()
  if not exe then
    return
  end
  local old = previous and not running(previous) and previous.buf or nil
  local win = old and mods == "" and vim.fn.bufwinid(old) or -1
  if win ~= -1 then
    vim.api.nvim_set_current_win(win)
    vim.cmd.enew({ bang = true })
  end
  if old and vim.api.nvim_buf_is_valid(old) then
    vim.api.nvim_buf_delete(old, { force = true })
  end
  if win == -1 then -- Only now, because the old window may just have closed.
    vim.cmd((mods ~= "" and mods or M.config().window) .. " new")
  end
  local buf = vim.api.nvim_get_current_buf()
  local job = vim.fn.jobstart(vim.list_extend({ exe }, args), {
    term = true,
    cwd = cwd,
    on_stdout = on_stdout,
    on_exit = function()
      -- In terminal mode the next key would close the finished output.
      if vim.api.nvim_get_current_buf() == buf then
        vim.cmd.stopinsert()
      end
    end,
  })
  return buf, job
end

---@class runs.Words
---@field help boolean
---@field complete boolean The CLI needs no selector from us.
---@field stop integer Position of "--" or one past the end.
---@field scope string[] Flags that decide which configurations exist.
---@field port integer

--- Read the words the way the CLI does. The selector is the first one that is
--- neither a flag nor the value of one.
---@param args string[]
---@return runs.Words
local function parse(args)
  local stop = #args + 1
  for i, arg in ipairs(args) do
    if arg == "--" then
      stop = i
      break
    end
  end
  local words = { help = false, complete = false, stop = stop, scope = {}, port = 5005 }
  local i = 2
  while i < stop do
    local arg = args[i]
    if arg == "--root" or arg == "--module" or arg == "--java-home" or arg == "--port" then
      i = i + 1
      if i >= stop or vim.startswith(args[i], "--") then
        words.complete = true -- The CLI explains the missing value.
      elseif arg == "--root" then
        vim.list_extend(words.scope, { arg, args[i] })
      elseif arg == "--port" then
        words.port = tonumber(args[i]) or words.port
      end
    elseif arg == "--workspace" then
      table.insert(words.scope, arg)
    elseif arg == "-h" or arg == "--help" then
      words.help = true
    elseif not vim.startswith(arg, "-") or arg == "--version" then
      words.complete = true -- The CLI takes --version for a selector here.
    end
    i = i + 1
  end
  return words
end

--- Show the output of a command that starts nothing.
---@param args string[]
---@param cwd string
---@param mods string
local function inspect(args, cwd, mods)
  if terminal(args, cwd, mods) then
    vim.bo.bufhidden = "wipe"
  end
end

--- List configurations without running project code.
---@param scope string[]
---@param cwd string
---@param on_report fun(report?: table, problem?: string)
local function scan(scope, cwd, on_report)
  local exe = executable()
  if exe then
    local cmd = vim.list_extend({ exe, "list", "--json" }, scope)
    vim.system(cmd, { cwd = cwd, text = true }, vim.schedule_wrap(function(result)
      local ok, report = pcall(vim.json.decode, result.stdout)
      on_report(ok and report or nil, vim.trim(result.stderr))
    end))
  end
end

--- Load nvim-dap if the user has it. Lua would also look for dap.lua in the
--- current directory, which can be any repository.
---@return table?
function M.dap()
  local path, cpath = package.path, package.cpath
  local function keep(paths)
    return table.concat(vim.tbl_filter(absolute, vim.split(paths, ";", { trimempty = true })), ";")
  end
  package.path, package.cpath = keep(path), keep(cpath)
  local ok, dap = pcall(require, "dap")
  package.path, package.cpath = path, cpath
  return ok and dap or nil
end

--- Attach nvim-dap to the JVM of a job.
---@param job integer
---@param words runs.Words
---@param cwd string
local function attach(job, words, cwd)
  local dap = M.dap()
  if not dap then
    return -- The terminal shows how to attach another debugger.
  end
  if not dap.adapters.java then
    return notify("nvim-dap has no java adapter to attach with. See :help runs-debug", vim.log.levels.WARN)
  end
  scan(words.scope, cwd, function(report)
    if vim.fn.jobwait({ job }, 0)[1] ~= -1 then
      return -- Something else can listen on the port by now.
    end
    -- nvim-jdtls finds the language server of the project with this. It
    -- compares it to a root from vim.fs, which has slashes on Windows too.
    local root = report and report.root and vim.fs.normalize(report.root, { expand_env = false })
    local problem = not root and "The project was not found again."
      or root:find("${", 1, true) and "nvim-dap would replace the ${ in " .. vim.fn.strtrans(root)
    if problem then
      return notify(("not attached to port %d. %s"):format(words.port, problem), vim.log.levels.WARN)
    end
    dap.run({
      type = "java",
      request = "attach",
      name = "Attach to runs",
      hostName = "127.0.0.1",
      port = words.port,
      cwd = root,
      -- Only a launch needs these. Without them nvim-jdtls derives a main class
      -- from the current buffer, here the terminal, and fails to resolve it.
      mainClass = "",
      projectName = "",
      modulePaths = {},
      classPaths = {},
      javaExec = "java",
    }, { new = true, filetype = "java" })
  end)
end

--- Whether the CLI has started a process. It never does before the confirmation.
--- On Linux Neovim only knows the children of the main thread, but a Go program
--- starts them from any thread.
---@param job integer
local function launched(job)
  local known, pid = pcall(vim.fn.jobpid, job)
  if not known then
    return false
  end
  for _, path in ipairs(vim.fn.glob("/proc/" .. pid .. "/task/*/children", true, true)) do
    local ok, children = pcall(vim.fn.readfile, path) -- The thread can be gone.
    if ok and #children > 0 then
      return true
    end
  end
  return #vim.api.nvim_get_proc_children(pid) > 0
end

--- Watch the output for the line the JVM prints when it listens. Probing the
--- port instead would use up the connection it waits for. Compare whole lines:
--- the launch summary can quote the same text, but indents or labels it. The
--- terminal can also echo it while nothing has been launched yet.
---@param port integer
---@param on_listen fun(job: integer)
local function watch(port, on_listen)
  local pending, found = "", false
  return function(job, data)
    if found then
      return
    end
    data[1] = pending .. data[1]
    -- A longer line is not the one. One byte more keeps it too long.
    pending = table.remove(data):sub(1, 4097)
    for _, line in ipairs(data) do
      line = #line > 4096 and "" or line
      -- A Windows console also reports its title between the lines.
      line = line:gsub("\27%].-\7", ""):gsub("\27%[[%d;?]*%a", ""):gsub("\r+$", "")
      local address = line:match("^Listening for transport dt_socket at address: (%S+)$")
      if address and tonumber((":" .. address):match(":(%d+)$")) == port and launched(job) then
        found = true
        return vim.schedule(function()
          on_listen(job)
        end)
      end
    end
  end
end

---@param args string[]
---@param cwd string
---@param mods string
local function launch(args, cwd, mods)
  local on_stdout
  if args[1] == "debug" then
    local words = parse(args)
    on_stdout = watch(words.port, function(job)
      attach(job, words, cwd)
    end)
  end
  local buf, job = terminal(args, cwd, mods, last, on_stdout)
  if buf and job then
    last = { args = args, cwd = cwd, buf = buf, job = job }
    -- The CLI asks for confirmation here.
    vim.cmd.startinsert()
  end
end

--- Write modified buffers as :make does, which goes on after a failure.
local function autowrite()
  if vim.o.autowrite or vim.o.autowriteall then
    local ok, problem = pcall(vim.cmd.wall)
    if not ok then
      notify("cannot write all buffers. " .. problem, vim.log.levels.WARN)
    end
  end
end

---@param item runs.Configuration
local function format(item)
  local kind = item.kind == "unknown" and item.type or item.kind:gsub("_", " ")
  local parts = { item.name, kind, item.id }
  if item.status == "unsupported" or item.status == "invalid" then
    local blocked = vim.iter(item.diagnostics):any(function(d)
      return d.severity == "error" and not d.ignorable
    end)
    table.insert(parts, blocked and item.status or "ignorable")
  end
  -- Names come from the repository and can hold control characters.
  return vim.fn.strtrans(table.concat(parts, "  ·  "))
end

--- Let the user choose a configuration and pass its full ID to on_choice.
---@param action string
---@param scope string[]
---@param cwd string
---@param on_choice fun(id: string)
local function pick(action, scope, cwd, on_choice)
  scan(scope, cwd, function(report, problem)
    if not report then
      return notify("cannot list configurations. " .. problem)
    end
    for _, d in ipairs(report.diagnostics) do
      local text = table.concat({ d.source and d.source .. ":" or "", d.message, d.hint or "" }, " ")
      notify(vim.fn.strtrans(vim.trim(text)), report.configurations and vim.log.levels.WARN)
    end
    if not report.configurations then
      return
    end
    ---@type runs.Configuration[]
    local items = vim.tbl_filter(function(item)
      return action ~= "debug" or (item.kind ~= "gradle" and item.kind ~= "maven")
    end, report.configurations)
    if #items == 0 then
      return notify(
        ("nothing to %s in %s. Add --workspace for private configurations."):format(action, report.root),
        vim.log.levels.WARN
      )
    end
    local prompt = action:gsub("^%l", string.upper) .. " configuration"
    vim.ui.select(items, { prompt = prompt, kind = "runs", format_item = format }, function(item)
      if item then
        -- Let a picker close its own windows first.
        vim.schedule(function()
          on_choice(item.id)
        end)
      end
    end)
  end)
end

--- Interrupt the latest launch as Ctrl-C in its terminal would.
local function stop()
  if last and running(last) then
    vim.api.nvim_chan_send(last.job, "\3")
  else
    notify("nothing is running", vim.log.levels.WARN)
  end
end

--- Repeat the latest launch.
---@param bang boolean Stop it first if it is still running.
---@param mods string
local function again(bang, mods)
  if not last then
    return notify("nothing was launched yet", vim.log.levels.WARN)
  end
  if running(last) then
    if not bang then
      return notify("the last launch is still running (add ! to stop it first)")
    end
    stop()
    -- The CLI kills a child that ignores the interrupt after three seconds.
    if vim.fn.jobwait({ last.job }, 5000)[1] == -1 then
      return notify("the last launch did not stop")
    end
  end
  autowrite()
  launch(last.args, last.cwd, mods)
end

local subcommands = { "run", "debug", "show", "last", "stop" }

--- Implements :Runs.
---@param opts vim.api.keyset.create_user_command.command_args
function M.command(opts)
  local args = opts.fargs
  local action = args[1] or "run"
  if not vim.list_contains(subcommands, action) then
    return notify(("unknown subcommand %s. Use %s."):format(action, table.concat(subcommands, ", ")))
  end
  if action == "last" or action == "stop" then
    if #args > 1 then
      return notify(action .. " takes no arguments")
    end
    if action == "stop" then
      return stop()
    end
    return again(opts.bang, opts.mods)
  end
  args[1] = action
  local cwd = vim.fn.getcwd()
  local words = parse(args)
  local open = launch
  if action == "show" or words.help then
    open = inspect
  else
    autowrite() -- The buffers can include the configurations.
  end
  if words.help or words.complete then
    return open(args, cwd, opts.mods)
  end
  pick(action, words.scope, cwd, function(id)
    table.insert(args, words.stop, id)
    open(args, cwd, opts.mods)
  end)
end

--- Completes :Runs with the candidates of the CLI's shell completion.
---@param lead string
---@param line string
---@param position integer
---@return string[]
function M.complete(lead, line, position)
  local ok, cmd = pcall(vim.api.nvim_parse_cmd, line:sub(1, position), {})
  while ok and cmd.nextcmd ~= "" do
    ok, cmd = pcall(vim.api.nvim_parse_cmd, cmd.nextcmd, {})
  end
  if not ok then
    return {}
  end
  local words = cmd.args or {}
  if lead == "" then
    table.insert(words, "")
  end
  if #words < 2 then
    return vim.tbl_filter(function(name)
      return vim.startswith(name, lead)
    end, subcommands)
  end
  -- What follows "--" belongs to the application and is none of our business.
  if not vim.list_contains({ "run", "debug", "show" }, words[1]) or vim.list_contains(vim.list_slice(words, 1, #words - 1), "--") then
    return {}
  end
  local exe = M.executable()
  if not exe then
    return {}
  end
  local command = vim.list_extend({ exe, "__complete" }, words)
  local result = vim.system(command, { text = true, timeout = 2000 }):wait()
  return vim.tbl_map(function(candidate)
    return (candidate:gsub("[\\%s]", "\\%0"))
  end, vim.split(result.stdout or "", "\n", { trimempty = true }))
end

return M
