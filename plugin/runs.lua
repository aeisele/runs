if vim.g.loaded_runs then
  return
end
vim.g.loaded_runs = true

vim.api.nvim_create_user_command("Runs", function(opts)
  require("runs").command(opts)
end, {
  nargs = "*",
  bang = true,
  desc = "Run, debug or inspect an IntelliJ run configuration",
  complete = function(...)
    return require("runs").complete(...)
  end,
})
