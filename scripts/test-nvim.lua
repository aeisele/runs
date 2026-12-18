-- Drive the plugin in a second Neovim with real keystrokes and the real CLI:
--   nvim -l scripts/test-nvim.lua ./runs
-- A recording Gradle wrapper stands in for the build. RUNS_GRADLE_TEST=1 adds
-- a real JVM started through the local Gradle.

local repo = vim.fn.fnamemodify(debug.getinfo(1, "S").source:sub(2), ":p:h:h")
local runs = vim.fn.fnamemodify(arg[1] or "runs", ":p")
runs = vim.fn.exepath(runs) -- Adds .exe on Windows.
assert(runs ~= "", "build the CLI first")
local windows = vim.fn.has("win32") == 1

local temp = vim.fn.resolve(vim.fn.tempname())
local project = vim.fs.joinpath(temp, "a project")
local record = vim.fs.joinpath(project, "started.txt")
local block = vim.fs.joinpath(project, "block")
local listen = vim.fs.joinpath(project, "listen")

local function write(path, text)
  vim.fn.mkdir(vim.fs.dirname(path), "p")
  local file = assert(io.open(path, "wb"))
  file:write(text)
  file:close()
end

local function configuration(name, type, options)
  return ([[<component name="ProjectRunConfigurationManager"><configuration name="%s" type="%s">
%s<method v="2"/></configuration></component>]]):format(name, type, options)
end

local gradle = [[<ExternalSystemSettings>
<option name="externalProjectPath" value="$PROJECT_DIR$"/>
<option name="externalSystemIdString" value="GRADLE"/>
<option name="taskNames"><list><option value="record"/></list></option>
</ExternalSystemSettings>]]
write(vim.fs.joinpath(project, ".run/a.run.xml"), configuration("My App", "GradleRunConfiguration", gradle))
write(
  vim.fs.joinpath(project, ".run/b.run.xml"),
  configuration("Main&#10;Class", "Application", [[<option name="MAIN_CLASS_NAME" value="example.Main"/>]])
)
write(vim.fs.joinpath(project, ".run/c.run.xml"), configuration("Script", "ShConfigurationType", ""))
write(vim.fs.joinpath(project, "settings.gradle"), "")
if windows then
  write(vim.fs.joinpath(project, "gradlew.bat"), "@echo started>>started.txt\r\n@echo hello from the build\r\n@if exist listen type listen\r\n"
      .. "@if exist block ping -n 60 127.0.0.1 >nul\r\n")
else
  write(
    vim.fs.joinpath(project, "gradlew"),
    '#!/bin/sh\necho started >>started.txt\necho "hello from the build"\n[ ! -e listen ] || cat listen\nif [ -e block ]; then echo $$ >pid; exec sleep 60; fi\n'
  )
  assert(vim.uv.fs_chmod(vim.fs.joinpath(project, "gradlew"), 493)) -- 0755
end
vim.fn.mkdir(vim.fs.joinpath(temp, "empty/.git"), "p")

local child

local function lua(code, ...)
  return vim.rpcrequest(child, "nvim_exec_lua", code, { ... })
end

local function wait(what, condition, timeout)
  if not vim.wait(timeout or 10000, condition, 20) then
    local state = vim.rpcrequest(child, "nvim_get_mode")
    local screen = state.blocking and "(blocked)"
      or lua("return vim.api.nvim_buf_get_lines(0, 0, -1, false)")
    error(("timeout waiting for %s\n%s\n%s"):format(what, vim.inspect(state), vim.inspect(screen)), 2)
  end
end

local function eq(expected, actual)
  if not vim.deep_equal(expected, actual) then
    error(("expected %s\ngot %s"):format(vim.inspect(expected), vim.inspect(actual)), 2)
  end
end

local function keys(text)
  vim.rpcrequest(child, "nvim_input", text)
end

-- End the launch from its terminal. Neovim can close the channel of :qall!
-- before it answers a request, so do not wait for an answer.
local function leave(how)
  vim.rpcnotify(child, "nvim_input", "<C-\\><C-n>:" .. how .. "<CR>")
end

local function text()
  return lua("return table.concat(vim.api.nvim_buf_get_lines(0, 0, -1, false), '\\n')")
end

local function shows(pattern)
  wait(pattern, function()
    return text():find(pattern, 1, true) ~= nil
  end)
end

local function mode(expected)
  wait("mode " .. expected, function()
    return vim.rpcrequest(child, "nvim_get_mode").mode == expected
  end)
end

local function starts()
  local file = io.open(record)
  if not file then
    return 0
  end
  local _, count = file:read("a"):gsub("started", "")
  file:close()
  return count
end

local function finished()
  wait("the process to exit", function()
    return lua("return vim.fn.jobwait({ vim.bo.channel }, 0)[1] ~= -1")
  end)
end

local function argv()
  return vim.list_slice(lua("return vim.api.nvim_get_chan_info(vim.bo.channel).argv"), 2)
end

local function notified(pattern)
  wait("notification " .. pattern, function()
    return lua("return table.concat(_G.notes, '\\n')"):find(pattern, 1, true) ~= nil
  end)
end

-- Replace vim.ui.select like a picker plugin and choose by label.
local function choose(label)
  lua([[
    local label = ...
    vim.ui.select = function(items, opts, on_choice)
      _G.labels = vim.tbl_map(opts.format_item, items)
      for i, item in ipairs(items) do
        if label ~= "" and vim.startswith(_G.labels[i], label) then
          return on_choice(item, i)
        end
      end
      on_choice(nil, nil)
    end
  ]], label)
end

-- Stand in for nvim-dap. With a Java adapter it records what it should run.
local function install_dap(adapter)
  lua([[
    local adapter = ...
    _G.sessions = {}
    package.preload.dap = function()
      return {
        adapters = { java = adapter and {} or nil },
        run = function(config, opts) table.insert(_G.sessions, { config, opts }) end,
      }
    end
  ]], adapter)
end

local function sessions()
  return lua("return _G.sessions")
end

local tests = {}
local function test(name, run)
  table.insert(tests, { name, run })
end

test("loads nothing until the command is used", function()
  eq(false, lua("return package.loaded.runs ~= nil"))
  eq(2, lua("return vim.fn.exists(':Runs')"))
end)

test("picks with the built-in menu and lets the CLI ask", function()
  keys(":Runs run<CR>")
  mode("c")
  keys("1<CR>")
  shows("Run? [Y/n]")
  eq({ "run", "intellij:.run/a.run.xml#0" }, argv())
  eq(0, starts())
  mode("t")
  keys("y")
  shows("hello from the build")
  finished()
  eq(1, starts())
  -- The output must survive the next key.
  mode("nt")
  keys("j")
  shows("hello from the build")
end)

test("starts nothing when declined", function()
  keys(":Runs run My\\ App<CR>")
  shows("Run? [Y/n]")
  keys("n")
  shows("Nothing was started.")
  finished()
  eq(0, starts())
end)

test("leaving the menu starts nothing", function()
  choose("")
  lua("vim.cmd.Runs()")
  wait("the menu", function()
    return lua("return _G.labels ~= nil")
  end)
  eq({
    "My App  ·  gradle  ·  intellij:.run/a.run.xml#0",
    "Main^@Class  ·  application  ·  intellij:.run/b.run.xml#0",
    "Script  ·  ShConfigurationType  ·  intellij:.run/c.run.xml#0  ·  unsupported",
  }, lua("return _G.labels"))
  eq(1, lua("return #vim.api.nvim_list_wins()"))
end)

test("offers no build tools to debug and inserts the choice before program arguments", function()
  choose("Main")
  keys(":Runs debug --port 6006 --root . -- a\\ b | \\\\\\\\srv --workspace<CR>")
  wait("a terminal", function()
    return lua("return vim.bo.buftype") == "terminal"
  end)
  eq({ "debug", "--port", "6006", "--root", ".", "intellij:.run/b.run.xml#0", "--", "a b", "|", "\\\\srv", "--workspace" }, argv())
  eq({ "Main", "Scri" }, lua("return vim.tbl_map(function(l) return l:sub(1, 4) end, _G.labels)"))
end)

test("leaves malformed flags to the CLI", function()
  choose("My App")
  lua("vim.cmd('tabnew'); vim.cmd('Runs debug --version')")
  eq({ "debug", "--version" }, argv())
  for _, flag in ipairs({ "--root", "--module", "--java-home", "--port" }) do
    for _, rest in ipairs({ "", " -- --workspace", " --workspace" }) do
      lua("vim.cmd('tabnew'); vim.cmd(...)", "Runs run " .. flag .. rest)
      eq("terminal", lua("return vim.bo.buftype"))
      eq(vim.split("run " .. flag .. rest, " "), argv())
    end
  end
  eq(vim.NIL, lua("return _G.labels"))
end)

local main = "intellij:.run/b.run.xml#0"
local function listening(port)
  return "Listening for transport dt_socket at address: " .. port .. "\n"
end

-- Let the wrapper print the lines and stay alive, like a JVM that listens.
local function pretend(lines)
  write(listen, lines)
  write(block, "")
end

local function stop()
  lua("vim.cmd.Runs('stop')")
  finished()
end

test("attaches nvim-dap when the JVM listens", function()
  install_dap(true)
  pretend(listening(5005))
  keys(":Runs debug " .. main .. "<CR>")
  shows("Debug? [Y/n]")
  eq({}, sessions())
  keys("y")
  wait("the session", function()
    return #sessions() > 0
  end)
  stop()
  local config, opts = unpack(sessions()[1])
  config.name = nil
  eq({
    type = "java",
    request = "attach",
    hostName = "127.0.0.1",
    port = 5005,
    cwd = vim.fs.normalize(project),
    -- nvim-jdtls replaces the configuration unless all of these are set.
    mainClass = "",
    projectName = "",
    modulePaths = {},
    classPaths = {},
    javaExec = "java",
  }, config)
  eq({ new = true, filetype = "java" }, opts)
  eq(1, #sessions())

  pretend(listening(6006) .. listening(6006))
  keys("<C-\\><C-n>:Runs debug " .. main .. " --batch --port 6006<CR>")
  wait("the second session", function()
    return #sessions() > 1
  end)
  stop()
  keys("<C-\\><C-n>:Runs last<CR>")
  wait("the third session", function()
    return #sessions() > 2
  end)
  stop()
  eq({ 5005, 6006, 6006 }, vim.tbl_map(function(session)
    return session[1].port
  end, sessions()))
end)

test("attaches to nothing but the chosen port of a debug launch", function()
  install_dap(true)
  pretend(listening(15005) .. listening(50051) .. listening(6006))
  for _, command in ipairs({ "debug " .. main .. " --batch", "run " .. main .. " --batch", "run 0 --batch" }) do
    keys("<C-\\><C-n>:Runs " .. command .. "<CR>")
    shows("address: 6006")
    vim.wait(300) -- Attaching takes a moment, so give it the chance.
    stop()
    pretend(listening(5005) .. listening(6006))
  end
  eq({}, sessions())
end)

test("attaches only after the question, whatever the repository says", function()
  install_dap(true)
  local text = "Listening for transport dt_socket at address: 5005"
  local quoted = text:gsub(" ", "\\ ")
  for _, columns in ipairs({ 80, 54, 52, 51, 50 }) do
    lua("vim.o.columns = ...", columns)
    keys(":Runs debug " .. main .. " -- " .. quoted .. " x" .. quoted .. "<CR>")
    shows("Debug? [Y/n]")
    keys("n")
    shows("Nothing was started.")
    finished()
    keys("<C-\\><C-n>")
  end
  eq({}, sessions())
end)

test("ignores what the terminal echoes before the question", function()
  install_dap(true)
  pretend("")
  -- The CLI has not read the terminal yet, so the terminal echoes this.
  local function type_early()
    lua([[
      vim.cmd.Runs({ args = { "debug", ... } })
      local line = "Listening for transport dt_socket at address: 5005\r"
      vim.api.nvim_chan_send(vim.bo.channel, line .. "Debug? [Y/n] yes\r" .. line .. "y")
    ]], main)
    -- The echo holds the question too. The real one follows the summary.
    wait("the question", function()
      return text():find("port=5005%s+Debug%? %[Y/n%]") ~= nil
    end)
    if not windows then
      shows("\nListening for transport dt_socket at address: 5005\n")
    end
  end
  type_early()
  keys("n")
  shows("Nothing was started.")
  finished()
  eq({}, sessions())
  eq(0, starts())

  pretend(listening(5005))
  keys("<C-\\><C-n>")
  type_early()
  keys("<CR>")
  wait("the session", function()
    return #sessions() > 0
  end)
  stop()
  eq(1, #sessions())
end)

-- Feed the watcher directly, because a pty decides itself how to split output.
local function feed(expected, output, size, how)
  local count = lua([[
    local expected, output, size, how, idle = ...
    _G.sessions = {}
    local start, system, scans = vim.fn.jobstart, vim.system, 0
    vim.system = function(...)
      scans = scans + 1
      return system(...)
    end
    vim.fn.jobstart = function(_, opts)
      -- Windows gives a console program without a terminal a child of its own,
      -- conhost.exe. The idle one must have none, like the CLI in its terminal.
      local job = how == "idle" and start(idle, { pty = true }) or start({
        vim.v.progpath, "--clean", "--headless", "--embed",
        "--cmd", "call jobstart([v:progpath, '--clean', '--headless', '--embed'])",
      })
      if how == "idle" then
        assert(vim.fn.jobwait({ job }, 100)[1] == -1, "the idle job ended")
        assert(#vim.api.nvim_get_proc_children(vim.fn.jobpid(job)) == 0, "the idle job has a child")
      else
        assert(vim.wait(5000, function()
          return #vim.api.nvim_get_proc_children(vim.fn.jobpid(job)) > 0
        end, 10))
      end
      for i = 1, #output, size do
        opts.on_stdout(job, vim.split(output:sub(i, i + size - 1), "\n"), "stdout")
      end
      if how == "gone" then
        vim.fn.jobstop(job)
        vim.fn.jobwait({ job })
      end
      return job
    end
    vim.cmd.Runs({ args = { "debug", "x" } })
    vim.fn.jobstart = start
    vim.wait(expected > 0 and 5000 or 300, function() return #_G.sessions > 0 end, 10)
    vim.system = system
    vim.cmd("silent! only!")
    -- Attaching starts with a scan, which can outlast the wait for a session.
    assert(how ~= "idle" or scans == 0, "tried to attach to the idle job")
    return #_G.sessions
  ]], expected, output, size, how or "launched", windows and { "ping", "-n", "60", "127.0.0.1" } or { "sleep", "60" })
  if count ~= expected then
    error(("expected %d sessions, got %d in pieces of %d from %q"):format(expected, count, size, output), 2)
  end
end

test("reads the line in any pieces and ignores a JVM that is gone", function()
  install_dap(true)
  local line = "Listening for transport dt_socket at address: "
  for size = 1, 60, 7 do
    feed(1, "\27[0mbuild\r\n\27[K" .. line .. "5005\27[K\r\n", size)
  end
  feed(0, line .. "50051\r\n", #line + 4)
  feed(0, "x " .. line .. "5005\r\n", 200)
  feed(0, line .. "5005\r\n", 200, "gone")
  feed(0, line .. "5005\r\n", 200, "idle")
  feed(1, "\27]0;gradlew.bat\7" .. line .. "127.0.0.1:5005\r\n", 200)
  feed(0, line .. "build-5005\r\n", 200)
  -- Wherever a long line is split, it means the same.
  for _, size in ipairs({ 1, 199, 4096, 4097, 9000 }) do
    feed(1, ("\27[K"):rep(50) .. line .. "5005\r\n", size)
    feed(0, ("\27[K"):rep(50) .. line .. "50051\r\n", size)
    feed(0, ("\27[K"):rep(2000) .. line .. "5005\r\n", size)
  end
end)

test("does not attach when the project cannot be found again", function()
  install_dap(true)
  lua([[
    local system = vim.system
    vim.system = function(cmd, ...)
      return system(vim.list_extend(cmd, { "--root", "missing" }), ...)
    end
  ]])
  feed(0, listening(5005), 200)
  notified("not attached to port 5005. The project was not found again.")
end)

test("does not attach where nvim-dap would change the project path", function()
  install_dap(true)
  local odd = vim.fs.joinpath(temp, "${file}")
  vim.fn.mkdir(vim.fs.joinpath(odd, ".git"), "p")
  lua("vim.cmd.cd(vim.fn.fnameescape(...))", odd)
  feed(0, listening(5005), 200)
  notified("nvim-dap would replace the ${")
end)

test("attaches for the project that the CLI found", function()
  install_dap(true)
  pretend(listening(5005))
  lua("vim.cmd.cd('.run')")
  keys(":Runs debug " .. main .. " --batch<CR>")
  wait("the session below the root", function()
    return #sessions() > 0
  end)
  stop()
  lua("vim.cmd.cd('../../empty')")
  keys("<C-\\><C-n>:Runs debug --root ../a\\ project " .. main .. " --batch<CR>")
  wait("the session with --root", function()
    return #sessions() > 1
  end)
  stop()
  local root = vim.fs.normalize(project)
  eq({ root, root }, vim.tbl_map(function(session)
    return session[1].cwd
  end, sessions()))
end)

test("never loads nvim-dap from the repository", function()
  local planted = vim.fs.joinpath(project, "dap.lua")
  write(planted, "_G.planted = true\nreturn { adapters = { java = {} }, run = function() end }\n")
  local home = vim.fs.joinpath(project, "~/dap.lua")
  write(home, table.concat(vim.fn.readfile(planted), "\n"))
  -- The default path spells the current directory differently on Windows.
  lua("package.path = './?.lua;~/?.lua;' .. package.path")
  local path = lua("return package.path")
  pretend(listening(5005))
  lua("vim.cmd.checkhealth('runs')")
  shows("nvim-dap is not installed")
  keys(":Runs debug " .. main .. " --batch<CR>")
  shows("address: 5005")
  vim.wait(300) -- Attaching takes a moment, so give it the chance.
  stop()
  eq(vim.NIL, lua("return _G.planted"))
  eq(path, lua("return package.path"))
  os.remove(planted)
  os.remove(home)
end)

test("says why nothing was attached", function()
  pretend(listening(5005))
  keys(":Runs debug " .. main .. " --batch<CR>") -- Without nvim-dap the CLI's hint is enough.
  shows("address: 5005")
  vim.wait(300)
  stop()
  eq({}, lua("return _G.notes"))
  install_dap(false)
  keys("<C-\\><C-n>:Runs last<CR>")
  notified("nvim-dap has no java adapter")
  eq({}, sessions())
end)

test("shows a configuration without starting anything", function()
  keys(":vertical Runs show My\\ App<CR>")
  shows("Running it starts")
  finished()
  mode("nt")
  eq("wipe", lua("return vim.bo.bufhidden"))
  eq("row", lua("return vim.fn.winlayout()[1]"))
  eq(0, starts())
end)

test("repeats the last launch in the same window", function()
  keys(":Runs run My\\ App --batch<CR>")
  shows("hello from the build")
  finished()
  mode("nt")
  local first = lua("return { vim.api.nvim_get_current_win(), vim.api.nvim_get_current_buf() }")
  keys("<C-w>p:Runs last<CR>")
  wait("the second start", function()
    return starts() == 2
  end)
  finished()
  eq(first[1], lua("return vim.api.nvim_get_current_win()"))
  eq(false, lua("return vim.api.nvim_buf_is_valid(...)", first[2]))
  eq({ "run", "My App", "--batch" }, argv())
  keys(":vertical Runs last<CR>") -- From the window that closes.
  wait("the third start", function()
    return starts() == 3
  end)
  finished()
  eq({ "row", 2 }, lua("return { vim.fn.winlayout()[1], #vim.api.nvim_list_wins() }"))
end)

test("stops and restarts a running launch", function()
  write(block, "")
  keys(":Runs run My\\ App --batch<CR>")
  shows("hello from the build")
  mode("t")
  keys("<C-\\><C-n>:Runs last<CR>")
  notified("still running (add ! to stop it first)")
  eq(1, starts())
  keys(":Runs! last<CR>")
  wait("the restart", function()
    return starts() == 2
  end)
  eq(2, lua("return #vim.api.nvim_list_wins()"))
  keys("<C-\\><C-n>:Runs stop<CR>")
  finished()
  keys(":Runs stop<CR>")
  notified("nothing is running")
end)

test("keeps a running launch while showing help", function()
  write(block, "")
  keys(":Runs run My\\ App --batch<CR>")
  shows("hello from the build")
  keys("<C-\\><C-n>:Runs debug --help<CR>")
  shows("Usage")
  eq("wipe", lua("return vim.bo.bufhidden"))
  keys(":wincmd p<CR>:Runs stop<CR>")
  finished()
  eq({ "run", "My App", "--batch" }, argv())
end)

if not windows then -- The batch wrapper cannot tell its process ID.
  for _, how in ipairs({ "bdelete!", "qall!" }) do
    test("leaves no process behind after :" .. how, function()
      write(block, "")
      keys(":Runs run My\\ App --batch<CR>")
      shows("hello from the build")
      local path, pid = vim.fs.joinpath(project, "pid"), nil
      wait("the process", function()
        pid = vim.fn.filereadable(path) == 1 and tonumber(vim.fn.readfile(path)[1])
        return pid and vim.uv.kill(pid, 0) == 0
      end)
      leave(how)
      eq(true, (vim.wait(5000, function()
        return vim.uv.kill(pid, 0) ~= 0
      end, 20)))
    end)
  end
end

if vim.env.RUNS_GRADLE_TEST == "1" then
  local source = vim.fs.joinpath(repo, "testdata/gradle-java")
  local jvm = vim.fs.joinpath(temp, "a jvm")
  for _, name in ipairs({ "build.gradle", "settings.gradle" }) do
    write(vim.fs.joinpath(jvm, name), table.concat(vim.fn.readfile(vim.fs.joinpath(source, name)), "\n"))
  end
  write(
    vim.fs.joinpath(jvm, "src/main/java/example/Wait.java"),
    [[package example;
public class Wait {
    public static void main(String[] args) throws Exception {
        System.out.println("pid=" + ProcessHandle.current().pid() + ";");
        Thread.sleep(120000);
    }
}]]
  )
  write(
    vim.fs.joinpath(jvm, ".run/Wait.run.xml"),
    configuration("Wait", "Application", [[<option name="MAIN_CLASS_NAME" value="example.Wait"/>]])
      :gsub('<method v="2"/>', '<method v="2"><option name="Make" enabled="true"/></method>')
  )

  for _, how in ipairs({ "Runs stop", "bdelete!", "qall!" }) do
    test("leaves no JVM behind after :" .. how, function()
      lua("vim.cmd.cd(...)", jvm)
      keys(":Runs run Wait<CR>")
      shows("Run? [Y/n]")
      keys("<CR>")
      local pid
      wait("the JVM", function()
        pid = tonumber(text():match("pid=(%d+);"))
        return pid ~= nil
      end, 180000)
      eq(0, vim.uv.kill(pid, 0))
      leave(how)
      eq(true, (vim.wait(5000, function()
        return vim.uv.kill(pid, 0) ~= 0
      end, 20)))
    end)
  end

  test("attaches when a real JVM is ready and waiting", function()
    -- Speak JDWP in place of nvim-dap: the handshake, then VirtualMachine.Resume.
    lua([[
      vim.cmd.cd(...)
      package.preload.dap = function()
        return {
          adapters = { java = {} },
          run = function(config)
            local socket = assert(vim.uv.new_tcp())
            socket:connect(config.hostName, config.port, function(problem)
              assert(not problem, problem)
              socket:write("JDWP-Handshake")
              local reply, resumed = "", false
              socket:read_start(function(_, data)
                reply = reply .. (data or "")
                if not resumed and #reply >= 14 then -- Events can follow at once.
                  assert(vim.startswith(reply, "JDWP-Handshake"), reply)
                  resumed = true
                  socket:write("\0\0\0\11\0\0\0\1\0\1\9")
                end
              end)
            end)
          end,
        }
      end
    ]], jvm)
    keys(":Runs debug Wait --port 5987 --batch<CR>")
    wait("the resumed JVM", function()
      return text():find("pid=%d+;") ~= nil
    end, 180000)
    lua("vim.cmd.Runs('stop')")
    finished()
  end)
end

test("survives a terminal that wipes itself", function()
  keys(":Runs run My\\ App --batch<CR>")
  shows("hello from the build")
  finished()
  lua("vim.bo.bufhidden = 'wipe'; vim.cmd.stopinsert()")
  keys("<C-\\><C-n>:Runs last<CR>")
  wait("the second start", function()
    return starts() == 2
  end)
end)

test("honors 'autowrite'", function()
  local path = vim.fs.joinpath(project, "Main.java")
  write(path, "old\n")
  lua("vim.cmd.edit('Main.java'); vim.api.nvim_buf_set_lines(0, 0, -1, true, { 'new' })")
  keys(":Runs run My\\ App --batch<CR>")
  shows("hello from the build")
  eq({ "old" }, vim.fn.readfile(path))
  finished()
  keys(":set autowrite | Runs last<CR>")
  wait("the file", function()
    -- Where 'backupskip' does not match, as on macOS, Neovim renames the old
    -- file before it writes the new one. In between there is none.
    local ok, lines = pcall(vim.fn.readfile, path)
    return ok and vim.deep_equal({ "new" }, lines)
  end)
end)

test("writes configurations before offering them and reports failures", function()
  lua([[
    vim.o.autowrite = true
    vim.cmd.edit('.run/a.run.xml')
    vim.cmd('silent %s/My App/Renamed/')
    vim.cmd('enew')
    vim.api.nvim_buf_set_lines(0, 0, -1, true, { 'unnamed' })
  ]])
  choose("Renamed")
  keys(":Runs run<CR>")
  shows("Run? [Y/n]")
  notified("cannot write all buffers")
  eq({ "run", "intellij:.run/a.run.xml#0" }, argv())
  local path = vim.fs.joinpath(project, ".run/a.run.xml")
  write(path, (table.concat(vim.fn.readfile(path), "\n"):gsub("Renamed", "My App")))
end)

test("completes subcommands and configurations", function()
  local function complete(line)
    return lua("return vim.fn.getcompletion(..., 'cmdline')", line)
  end
  eq({ "run", "debug", "show", "last", "stop" }, complete("Runs "))
  eq({ "stop" }, complete("vertical Runs st"))
  eq({ "show" }, complete("set ignorecase | Runs sh"))
  eq({}, complete("5Runs sh"))
  eq({ "My\\ App" }, complete("Runs run My\\ A"))
  eq({ "1", "intellij:.run/b.run.xml#0", "2", "Script", "intellij:.run/c.run.xml#0" }, complete("Runs debug "))
  eq({ "--workspace" }, complete("Runs show --w"))
  lua("_G.system = vim.system; vim.system = function() error('started a process') end")
  eq({}, complete("Runs run 0 -- --token a"))
  lua("vim.system = _G.system")
  eq({}, complete("Runs last "))
end)

test("finds the executable on PATH but not in the current directory", function()
  local name = windows and "runs.exe" or "runs"
  local copy, planted = vim.fs.joinpath(temp, "bin", name), vim.fs.joinpath(project, name)
  vim.fn.mkdir(vim.fs.joinpath(temp, "bin"), "p")
  assert(vim.uv.fs_copyfile(runs, copy))
  assert(vim.uv.fs_copyfile(runs, planted))
  vim.fn.mkdir(vim.fs.joinpath(project, "~/bin"), "p")
  assert(vim.uv.fs_copyfile(runs, vim.fs.joinpath(project, "~/bin", name)))
  local function find(cmd, ...)
    return lua([[
      local cmd, separator = ...
      vim.g.runs = { cmd = cmd }
      vim.env.PATH = table.concat({ select(3, ...) }, separator)
      local path = require("runs").executable()
      return path and vim.fs.normalize(path)
    ]], cmd, windows and ";" or ":", ...)
  end
  eq(vim.NIL, find(name, ".", "~/bin"))
  eq(copy, find(name, ".", vim.fs.joinpath(temp, "bin")))
  eq(copy, find(copy, "."))
  eq(vim.NIL, find("./" .. name, "."))
  lua("vim.env.PWD = ...", project)
  eq(vim.NIL, find("$PWD/" .. name, "."))
  if windows then -- The current drive would decide.
    eq(vim.NIL, find(name, temp:sub(3) .. "/bin"))
    eq(vim.NIL, find(copy:sub(3), "."))
  end
  os.remove(planted)
end)

test("explains what is missing", function()
  lua("vim.cmd.Runs('last')")
  notified("nothing was launched yet")
  lua("vim.cmd.Runs('rnu')")
  notified("unknown subcommand rnu")
  lua("vim.cmd.Runs({ args = { 'run', '--root', 'missing' } })")
  notified("No accessible project root.")
  lua("vim.cmd.cd('../empty'); vim.cmd.Runs('run')")
  notified("nothing to run in")
  lua("vim.g.runs = { cmd = '/missing/runs' }; vim.cmd.Runs('run')")
  notified("executable not found")
  eq({}, lua("return vim.fn.getcompletion('Runs run ', 'cmdline')"))
end)

test("reports broken files and still offers the rest", function()
  write(vim.fs.joinpath(project, ".run/z.run.xml"), "<broken")
  choose("")
  lua("vim.cmd.Runs('run')")
  notified(".run/z.run.xml: Malformed")
  wait("the menu", function()
    return lua("return _G.labels ~= nil")
  end)
  os.remove(vim.fs.joinpath(project, ".run/z.run.xml"))
end)

test("passes the health check", function()
  lua("vim.g.runs = { cmd = vim.g.runs.cmd, wndow = 'tab' }; vim.cmd.checkhealth('runs')")
  shows("Unknown field vim.g.runs.wndow")
  shows("3 shared configurations in")
  shows("nvim-dap is not installed")
  eq(nil, text():find("ERROR", 1, true))
  lua("vim.g.runs = { cmd = '/missing/runs' }; vim.cmd.checkhealth('runs')")
  shows("ERROR runs executable not found")
end)

test("documents itself", function()
  lua("vim.cmd.helptags(vim.fs.joinpath(..., 'doc')); vim.cmd.help('runs.txt')", repo)
  shows("runs.txt")
end)

local failed = 0
for _, case in ipairs(tests) do
  os.remove(record)
  os.remove(block)
  os.remove(listen)
  os.remove(vim.fs.joinpath(project, "pid"))
  child = vim.fn.jobstart(
    { vim.v.progpath, "--clean", "--embed", "--headless", "--cmd", "lua vim.opt.rtp:prepend(vim.env.RUNS_REPO)" },
    { rpc = true, cwd = project, env = { RUNS_REPO = repo, NO_COLOR = "1" } }
  )
  lua([[
    vim.g.runs = { cmd = ... }
    _G.notes = {}
    vim.notify = function(message) table.insert(_G.notes, message) end
  ]], runs)
  local ok, problem = xpcall(case[2], debug.traceback)
  print((ok and "ok    " or "FAIL  ") .. case[1])
  if not ok then
    failed = failed + 1
    print(problem)
  end
  vim.fn.jobstop(child)
  vim.fn.jobwait({ child }, 5000)
end
vim.fn.delete(temp, "rf")
os.exit(failed == 0 and 0 or 1)
