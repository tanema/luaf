-- These are standard library functions that can be expressed in plain lua. This
-- makes more of the stdlib portable as it minimizes the native calls that would
-- need to be handled in the vm.
-- required libs: io, string, coroutine, table

function assert(...)
  if select("#", ...) < 1 then error("bad argument #1 to 'assert' (value expected)", 2) end
  if not (...) then
    if select("#", ...) >= 2 then error((select(2, ...)), 2) end
    error("assertion failed!", 2)
  end
  return ...
end

function dofile(filename) return assert(loadfile(filename))() end

function pairs(...)
  if select("#", ...) == 0 then error("bad argument #1 to 'pairs' (value expected)", 2) end
  local t = ...
  local mt = getmetatable(t)
  if mt and mt.__pairs then
    return mt.__pairs(t)
  else
    return next, t, nil
  end
end

local function ipairs_iterator(t, i)
  if i ~= nil then
    i = i + 1
    local v = t[i]
    if v ~= nil then return i, v end
  end
  return nil
end

function ipairs(...)
  if select("#", ...) == 0 then error("bad argument #1 to 'ipairs' (value expected)", 2) end
  return ipairs_iterator, (...), 0
end

function print(...)
  local args = { ... }
  local num_args = select("#", ...)

  for i = 1, num_args do
    io.write(tostring(args[i]))
    if i < num_args then io.write("\t") end
  end
  io.write("\n")
end

function select(index, ...)
  if index == "#" then return table.pack(...).n end

  local n = tonumber(index)
  if not n or n % 1 ~= 0 or n == 0 then
    error("bad argument #1 to 'select' (number expected, got " .. type(index) .. ")", 2)
  end

  local args = table.pack(...)
  if n < 0 then n = args.n + n + 1 end

  if n < 1 or n > args.n + 1 then error("bad argument #1 to 'select' (index out of range)", 2) end

  return table.unpack(args, n, args.n)
end

function pcall(f, ...)
  return xpcall(f, function(err) return err end, ...)
end

local function inspect(tbl, indent)
  if type(tbl) ~= "table" then
    print(tbl)
    return
  end

  indent = indent or 0
  local prefix = string.rep("  ", indent)
  for k, v in pairs(tbl) do
    if type(v) == "table" then
      print(prefix .. tostring(k) .. ":")
      inspect(v, indent + 1)
    else
      print(prefix .. tostring(k) .. ": " .. tostring(v))
    end
  end
end

local function builtinTestingRun()
  local spec = require("testing")
  local suffix = "_test.lua"
  local dirPath = arg[0]

  if dirPath == nil then dirPath = "." end

  local info, err = io.stat(dirPath)
  if err then error(dirPath .. "does not exist: " .. tostring(err)) end

  if not info.dir then
    require(dirPath)
  else
    local walkErr = io.walk(dirPath, function(path, info)
      if not info.dir and info.name:sub(-#suffix) == suffix then require(path) end
    end)
    if walkErr ~= nil then
      print(walkErr)
      os.exit(1)
    end
  end

  if not spec.run({ verbose = _G["verbose"], color = _G["color"] }) then os.exit(1) end
end

local repl = {
  _buffer = "",
}

function repl:handleline(line)
  local chunk = self._buffer .. line
  local f, err = load("return " .. chunk, "=REPL", "t", _G)
  if not f then
    f, err = load(chunk, "=REPL", "t", _G)
  end

  if not f then
    if tostring(err):sub(-5) == "<eof>" then
      self._buffer = chunk .. "\n"
      return
    end
    self._buffer = ""
    io.stderr:write(tostring(err), "\n")
    return
  end

  self._buffer = ""
  local results = table.pack(pcall(f))
  if not results[1] then
    io.stderr:write(tostring(results[2]), "\n")
  elseif results.n > 1 then
    print(table.unpack(results, 2, results.n))
  end
end

function repl:run(prompt, exitword)
  prompt = prompt or ">"
  exitword = exitword or "exit"
  while true do
    local line, err = io.readline(self._buffer == "" and prompt .. " " or prompt .. "> ")
    if err == "interrupt" then
      if self._buffer == "" then return end
      self._buffer = ""
      io.stderr:write("Press ctrl-c again to quit.\n")
    elseif not line or line == exitword then
      self._buffer = ""
      return
    else
      self:handleline(line)
    end
  end
end

-- Standard Library Implementations in Lua rather than host lang.
-- These are methods that are often just aliases or reduced functionality of other APIs.
-- The ideal is to have everything that is possible in the standard library written
-- in lua so that if we implement a JIT, it can be optimized as well.
debug.debug = function() repl:run("lua_debug>", "cont") end
---@TODO these are just the same, but the std functions need more restrictions.
setmetatable = debug.setmetatable
getmetatable = debug.getmetatable
string.len = function(str)
  assert(
    type(str) == "string" or type(str) == "number",
    string.format("bad argument #1 to 'len' (string expected, got %s)", type(str))
  )
  return rawlen(tostring(str))
end

__LUAF__BuiltinSupport__ = {
  test = builtinTestingRun,
  repl = repl,
  inspect = inspect,
}
