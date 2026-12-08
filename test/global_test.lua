local t = require("internal.runtime.lib.test")
local globalTests = {}

local function run(src, env)
  env = env or {}
  local fn = assert(load(src, "global", "t", env))
  return env, fn()
end

function globalTests.testUndeclaredGlobalsByDefault()
  local env = run("x = 1; y = x + 1")
  t.assert.Eq(1, env.x)
  t.assert.Eq(2, env.y)
end

function globalTests.testDeclaredGlobalReadsAndWritesEnv()
  local env, val = run("global x, y; y = x + 1; return x", { x = 5 })
  t.assert.Eq(5, val)
  t.assert.Eq(6, env.y)
end

function globalTests.testDeclaredGlobalSeesChangesFromOtherFunctions()
  local _, val = run([[
    global x
    local function set() _ENV.x = 9 end
    x = 1
    set()
    return x
  ]])
  t.assert.Eq(9, val)
end

function globalTests.testDeclarationVoidsImplicitGlobals()
  t.assert.SyntaxError("global x; y = 1", "variable 'y' not declared")
  t.assert.SyntaxError("global x; return y", "variable 'y' not declared")
  t.assert.SyntaxError("global x; do y = 1 end", "variable 'y' not declared")
  t.assert.SyntaxError("global x; local f = function() return y end", "variable 'y' not declared")
  t.assert.SyntaxError("local function f() global x; return y end", "variable 'y' not declared")
end

function globalTests.testDeclarationEndsWithBlock()
  local env = run("do global x; x = 1 end; y = 2")
  t.assert.Eq(1, env.x)
  t.assert.Eq(2, env.y)
end

function globalTests.testCollectiveDeclaration()
  local env = run("global x; global *; y = 2")
  t.assert.Eq(2, env.y)
  t.assert.SyntaxError("global *; global x; y = 2", "variable 'y' not declared")
end

function globalTests.testConstGlobals()
  t.assert.SyntaxError("global x <const>; x = 1", "attempt to assign to const variable 'x'")
  t.assert.SyntaxError("global <const> a, b; b = 1", "attempt to assign to const variable 'b'")
  t.assert.SyntaxError("global <const> *; y = 1", "attempt to assign to const variable 'y'")
  t.assert.SyntaxError("global x <const>; x += 1", "attempt to assign to const variable 'x'")
  t.assert.SyntaxError("global x <const>; function x() end", "attempt to assign to const variable 'x'")
  local env, val = run("global <const> *; return x", { x = 3 })
  t.assert.Eq(3, val)
  t.assert.Nil(rawget(env, "y"))
end

function globalTests.testConstGlobalTableIsWritable()
  local env = run("global tbl <const>; tbl.a = 1", { tbl = {} })
  t.assert.Eq(1, env.tbl.a)
end

function globalTests.testGlobalAttributes()
  t.assert.SyntaxError("global x <close>", "global variables cannot be to-be-closed")
  t.assert.SyntaxError("global x <foo>", "unknown attribute 'foo'")
end

function globalTests.testGlobalInitialization()
  local env = run("global a, b, c = 1, 2; global x <const> = 3")
  t.assert.Eq(1, env.a)
  t.assert.Eq(2, env.b)
  t.assert.Nil(env.c)
  t.assert.Eq(3, env.x)
end

function globalTests.testGlobalInitializationEvaluatesAllValues()
  local env = run("global a = 1, (function() b = 2 end)()")
  t.assert.Eq(1, env.a)
  t.assert.Eq(2, env.b)
end

function globalTests.testGlobalInitializationUsesOuterScope()
  local _, val = run("local x = 4; do global x = x + 1 end; return x + _ENV.x")
  t.assert.Eq(9, val)
end

function globalTests.testGlobalFunction()
  local env = run("do global function f(n) if n == 0 then return 0 end return f(n - 1) + 1 end end")
  t.assert.Eq(3, env.f(3))
  t.assert.SyntaxError("global function f() end; y = 1", "variable 'y' not declared")
end

function globalTests.testLocalShadowsEarlierGlobal()
  local env, val = run("global x; local x = 2; x = 3; return x", { x = 1 })
  t.assert.Eq(3, val)
  t.assert.Eq(1, env.x)
end

function globalTests.testGlobalShadowsEarlierLocal()
  local env, val = run("local x = 2; global x; x = 3; return x", { x = 1 })
  t.assert.Eq(3, val)
  t.assert.Eq(3, env.x)
end

function globalTests.testGlobalShadowsUpvalue()
  local env, val = run([[
    local x = 1
    local function f() global x; x = 5 end
    f()
    return x
  ]])
  t.assert.Eq(1, val)
  t.assert.Eq(5, env.x)
end

function globalTests.testDisabledGlobalsConfig()
  t.assert.SyntaxError("---@disable globals\nx = 1", "variable 'x' not declared")
  local env = run("---@disable globals\nglobal x; x = 1")
  t.assert.Eq(1, env.x)
  env = run("---@disable globals\nglobal *; y = 1")
  t.assert.Eq(1, env.y)
end

return globalTests
