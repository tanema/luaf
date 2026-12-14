describe("global", function()
  local function run(src, env)
    env = env or {}
    local fn = assert(load(src, "global", "t", env))
    return env, fn()
  end

  it("undeclared globals by default", function()
    local env = run("x = 1; y = x + 1")
    assert.Eq(1, env.x)
    assert.Eq(2, env.y)
  end)

  it("declared global reads and writes env", function()
    local env, val = run("global x, y; y = x + 1; return x", { x = 5 })
    assert.Eq(5, val)
    assert.Eq(6, env.y)
  end)

  it("declared global sees changes from other functions", function()
    local _, val = run([[
    global x
    local function set() _ENV.x = 9 end
    x = 1
    set()
    return x
  ]])
    assert.Eq(9, val)
  end)

  it("declaration voids implicit globals", function()
    assert.SyntaxError("global x; y = 1", "variable 'y' not declared")
    assert.SyntaxError("global x; return y", "variable 'y' not declared")
    assert.SyntaxError("global x; do y = 1 end", "variable 'y' not declared")
    assert.SyntaxError("global x; local f = function() return y end", "variable 'y' not declared")
    assert.SyntaxError("local function f() global x; return y end", "variable 'y' not declared")
  end)

  it("declaration ends with block", function()
    local env = run("do global x; x = 1 end; y = 2")
    assert.Eq(1, env.x)
    assert.Eq(2, env.y)
  end)

  it("collective declaration", function()
    local env = run("global x; global *; y = 2")
    assert.Eq(2, env.y)
    assert.SyntaxError("global *; global x; y = 2", "variable 'y' not declared")
  end)

  it("const globals", function()
    assert.SyntaxError("global x <const>; x = 1", "attempt to assign to const variable 'x'")
    assert.SyntaxError("global <const> a, b; b = 1", "attempt to assign to const variable 'b'")
    assert.SyntaxError("global <const> *; y = 1", "attempt to assign to const variable 'y'")
    assert.SyntaxError("global x <const>; x += 1", "attempt to assign to const variable 'x'")
    assert.SyntaxError("global x <const>; function x() end", "attempt to assign to const variable 'x'")
    local env, val = run("global <const> *; return x", { x = 3 })
    assert.Eq(3, val)
    assert.Nil(rawget(env, "y"))
  end)

  it("const global table is writable", function()
    local env = run("global tbl <const>; tbl.a = 1", { tbl = {} })
    assert.Eq(1, env.tbl.a)
  end)

  it("global attributes", function()
    assert.SyntaxError("global x <close>", "global variables cannot be to-be-closed")
    assert.SyntaxError("global x <foo>", "unknown attribute 'foo'")
  end)

  it("global initialization", function()
    local env = run("global a, b, c = 1, 2; global x <const> = 3")
    assert.Eq(1, env.a)
    assert.Eq(2, env.b)
    assert.Nil(env.c)
    assert.Eq(3, env.x)
  end)

  it("global initialization evaluates all values", function()
    local env = run("global a = 1, (function() b = 2 end)()")
    assert.Eq(1, env.a)
    assert.Eq(2, env.b)
  end)

  it("global initialization uses outer scope", function()
    local _, val = run("local x = 4; do global x = x + 1 end; return x + _ENV.x")
    assert.Eq(9, val)
  end)

  it("global function", function()
    local env = run("do global function f(n) if n == 0 then return 0 end return f(n - 1) + 1 end end")
    assert.Eq(3, env.f(3))
    assert.SyntaxError("global function f() end; y = 1", "variable 'y' not declared")
  end)

  it("local shadows earlier global", function()
    local env, val = run("global x; local x = 2; x = 3; return x", { x = 1 })
    assert.Eq(3, val)
    assert.Eq(1, env.x)
  end)

  it("global shadows earlier local", function()
    local env, val = run("local x = 2; global x; x = 3; return x", { x = 1 })
    assert.Eq(3, val)
    assert.Eq(3, env.x)
  end)

  it("global shadows upvalue", function()
    local env, val = run([[
    local x = 1
    local function f() global x; x = 5 end
    f()
    return x
  ]])
    assert.Eq(1, val)
    assert.Eq(5, env.x)
  end)

  it("disabled globals config", function()
    assert.SyntaxError("---@disable globals\nx = 1", "variable 'x' not declared")
    local env = run("---@disable globals\nglobal x; x = 1")
    assert.Eq(1, env.x)
    env = run("---@disable globals\nglobal *; y = 1")
    assert.Eq(1, env.y)
  end)
end)
