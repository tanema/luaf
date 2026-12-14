describe("<close> attr", function()
  it("can use the close attribute", function()
    local closed = false
    local function test()
      local a <close> = setmetatable({}, {
        __close = function() closed = true end,
      })
    end
    test()
    assert.True(closed, "close not called")
  end)

  local function callAll(fns)
    local res = {}
    for i, fn in ipairs(fns) do
      res[i] = fn()
    end
    return res
  end

  it("closes for each iteration of a while loop", function()
    local fns, i = {}, 1
    while i <= 3 do
      local v = i
      fns[#fns + 1] = function() return v end
      i = i + 1
    end
    local _, _, _ = "a", "b", "c"
    assert.Eq({ 1, 2, 3 }, callAll(fns))
  end)

  it("closes for each iteration of a repeat loop", function()
    local fns, i = {}, 1
    repeat
      local v = i
      fns[#fns + 1] = function() return v end
      i = i + 1
    until v >= 3
    local _, _, _ = "a", "b", "c"
    assert.Eq({ 1, 2, 3 }, callAll(fns))
  end)

  it("closes upvalues when break is called", function()
    local fns, i = {}, 1
    while true do
      local v = i
      fns[#fns + 1] = function() return v end
      if i >= 3 then break end
      i = i + 1
    end
    local _, _, _ = "a", "b", "c"
    assert.Eq({ 1, 2, 3 }, callAll(fns))
  end)

  it("break from nested loop", function()
    local fns = {}
    for i = 1, 2 do
      while true do
        local v = i
        fns[#fns + 1] = function() return v end
        break
      end
    end
    local _, _, _ = "a", "b", "c"
    assert.Eq({ 1, 2 }, callAll(fns))
  end)

  it("forward goto closes upvalues", function()
    local f
    do
      local x = 10
      f = function() return x end
      goto out
    end
    ::out::
    local y = 20
    assert.Eq(10, f())
    assert.Eq(20, y)
  end)

  local function closer(log, name, raise)
    return setmetatable({}, {
      __close = function(_, err)
        log[#log + 1] = name .. ":" .. tostring(err)
        if raise then error(raise, 0) end
      end,
    })
  end

  it("closes at block exit in reverse order", function()
    local log = {}
    do
      local a <close> = closer(log, "a")
      local b <close> = closer(log, "b")
      log[#log + 1] = "body"
    end
    log[#log + 1] = "after"
    assert.Eq({ "body", "b:nil", "a:nil", "after" }, log)
  end)

  it("closes each loop iteration", function()
    local log = {}
    for i = 1, 3 do
      local v <close> = closer(log, tostring(i))
    end
    assert.Eq({ "1:nil", "2:nil", "3:nil" }, log)
  end)

  it("closes on break and goto", function()
    local log = {}
    while true do
      local v <close> = closer(log, "break")
      break
    end
    do
      local v <close> = closer(log, "goto")
      goto out
    end
    ::out::
    assert.Eq({ "break:nil", "goto:nil" }, log)
  end)

  it("should not close nil and false", function()
    local function f()
      local a <close> = nil
      local b <close> = false
      return "ok"
    end
    assert.Eq("ok", f())
  end)

  it("should error on non closable value declaration", function()
    local reached = false
    local ok, err = pcall(function()
      local x <close> = {}
      reached = true
    end)
    assert.False(ok)
    assert.Contains(err, "variable 'x' got a non-closable value")
    assert.False(reached)
  end)

  it("close removed after declaration errors", function()
    local mt = { __close = function() end }
    local ok, err = pcall(function()
      local x <close> = setmetatable({}, mt)
      mt.__close = nil
    end)
    assert.False(ok)
    assert.Contains(err, "metamethod 'close'")
  end)

  it("return values survive close", function()
    local log = {}
    local function f()
      local a <close> = closer(log, "a")
      local x, y = 1, 2
      return x, y, "three"
    end
    assert.Eq({ 1, 2, "three" }, { f() })
    assert.Eq({ "a:nil" }, log)
  end)

  it("return call closes after call", function()
    local log = {}
    local function g()
      log[#log + 1] = "g"
      return "g"
    end
    local function f()
      local a <close> = closer(log, "a")
      return g()
    end
    assert.Eq("g", f())
    assert.Eq({ "g", "a:nil" }, log)
  end)

  it("error is passed to close", function()
    local log = {}
    local ok, err = pcall(function()
      local a <close> = closer(log, "a")
      error("boom", 0)
    end)
    assert.False(ok)
    assert.Eq("boom", err)
    assert.Eq({ "a:boom" }, log)
  end)

  it("close errors replace pending error", function()
    local log = {}
    local ok, err = pcall(function()
      local a <close> = closer(log, "a", "from a")
      local b <close> = closer(log, "b", "from b")
      error("boom", 0)
    end)
    assert.False(ok)
    assert.Eq("from a", err)
    assert.Eq({ "b:boom", "a:from b" }, log)
  end)

  it("close error on normal exit is raised", function()
    local log = {}
    local ok, err = pcall(function()
      local a <close> = closer(log, "a")
      local b <close> = closer(log, "b", "from b")
      return "unreached"
    end)
    assert.False(ok)
    assert.Eq("from b", err)
    assert.Eq({ "b:nil", "a:from b" }, log)
  end)

  it("close error at block exit is raised", function()
    local log = {}
    local ok, err = pcall(function()
      do
        local a <close> = closer(log, "a", "from a")
      end
      log[#log + 1] = "unreached"
    end)
    assert.False(ok)
    assert.Eq("from a", err)
    assert.Eq({ "a:nil" }, log)
  end)
end)
