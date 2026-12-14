describe("events", function()
  it("env with index to globals", function()
    _G.X, _G.B = 20, 30
    do
      local _ENV = setmetatable({}, { __index = _G })
      X = X + 10
      assert.Eq(30, X)
      assert.Eq(20, _G.X)
      B = false
      assert.Eq(false, B)
      _ENV["B"] = nil
      assert.Eq(30, B)
    end
    _G.X, _G.B = nil, nil
  end)

  it("protected metatable", function()
    assert.Nil(getmetatable({}))
    assert.Nil(getmetatable(4))
    assert.Nil(getmetatable(nil))
    local a = { name = "NAME" }
    setmetatable(a, {
      __metatable = "xuxu",
      __tostring = function(x) return x.name end,
    })
    assert.Eq("xuxu", getmetatable(a))
    assert.Eq("NAME", tostring(a))
    assert.False(pcall(setmetatable, a, {}))
    a.name = "gororoba"
    assert.Eq("gororoba", tostring(a))
  end)

  it("set and remove metatable", function()
    local a, mt = { 10, 20, 30, x = "10", y = "20" }, {}
    assert.Eq(a, setmetatable(a, mt))
    assert.Eq(mt, getmetatable(a))
    assert.Eq(a, setmetatable(a, nil))
    assert.Nil(getmetatable(a))
    assert.Eq(a, setmetatable(a, mt))
  end)

  it("index function", function()
    local mt = {}
    local a = setmetatable({ 10, 20, 30, x = "10", y = "20" }, mt)
    mt.__index = function(tbl, i, e)
      assert.Nil(e)
      local p = rawget(tbl, "parent")
      return (p and p[i] + 3), "dummy return"
    end
    a.parent = { z = 25, x = 12, [4] = 24 }
    assert.Eq(10, a[1])
    assert.Eq(28, a.z)
    assert.Eq(27, a[4])
    assert.Eq("10", a.x)
  end)

  it("new index function", function()
    local mt = {}
    local a = setmetatable({}, mt)
    setmetatable(mt, mt)
    mt.__newindex = function(tbl, i, v) rawset(tbl, i, v - 3) end
    a[1] = 30
    a.x = "101"
    a[5] = 200
    assert.Eq(27, a[1])
    assert.Eq(98, a.x)
    assert.Eq(197, a[5])
  end)

  it("new index is its own table", function()
    local mt = {}
    mt.__newindex = mt
    local tbl = setmetatable({}, mt)
    tbl[1] = 10
    assert.Eq(10, mt[1])
  end)

  it("index and new index tables", function()
    local c = {}
    local a = setmetatable({}, { __newindex = c, __index = c })
    a[1] = 10
    a[2] = 20
    a[3] = 90
    for i = 4, 20 do
      a[i] = i * 10
    end
    assert.Eq(10, a[1])
    assert.Eq(20, a[2])
    assert.Eq(90, a[3])
    for i = 4, 20 do
      assert.Eq(i * 10, a[i])
    end
    assert.Nil(next(a))
  end)

  it("chained index", function()
    local a
    a = setmetatable({}, {
      __index = setmetatable({}, {
        __index = setmetatable({}, {
          __index = function(_, n) return a[n - 3] + 4, "lixo" end,
        }),
      }),
    })
    a[0] = 20
    for i = 0, 10 do
      assert.Eq(20 + i * 4, a[i * 3])
    end
  end)

  it("new index only for absent keys", function()
    local foi
    local a = {}
    for i = 1, 10 do
      a[i] = 0
      a["a" .. i] = 0
    end
    setmetatable(a, {
      __newindex = function(tbl, k, v)
        foi = true
        rawset(tbl, k, v)
      end,
    })
    foi = false
    a[1] = 0
    assert.False(foi)
    foi = false
    a["a1"] = 0
    assert.False(foi)
    foi = false
    a["a11"] = 0
    assert.True(foi)
    foi = false
    a[11] = 0
    assert.True(foi)
    foi = false
    a[1] = nil
    assert.False(foi)
    a[1] = nil
    foi = false
    a[1] = nil
    assert.True(foi)
  end)

  it("call metamethod", function()
    local a = setmetatable({}, { __call = function(tbl, ...) return tbl, { ... } end })
    local x, y = a(table.unpack({ "a", 1 }))
    assert.Eq(a, x)
    assert.Eq({ "a", 1 }, y)
    x, y = a()
    assert.Eq(a, x)
    assert.Eq({}, y)
  end)

  -- capturingMeta returns a metatable whose operator metamethods record their
  -- name and arguments in the returned capture table and return the first operand.
  local function capturingMeta()
    local mt, cap = {}, {}
    local function f(op)
      return function(...)
        for k in pairs(cap) do
          cap[k] = nil
        end
        cap[0] = op
        for i, v in ipairs({ ... }) do
          cap[i] = v
        end
        return (...)
      end
    end
    for _, op in ipairs({
      "add",
      "sub",
      "mul",
      "div",
      "idiv",
      "mod",
      "unm",
      "pow",
      "len",
      "band",
      "bor",
      "bxor",
      "shl",
      "shr",
      "bnot",
      "lt",
      "le",
    }) do
      mt["__" .. op] = f(op)
    end
    local function checkcap(expected)
      assert.Eq(#expected, #cap + 1)
      for i = 1, #expected do
        assert.Eq(expected[i], cap[i - 1])
        assert.Eq(math.type(expected[i]), math.type(cap[i - 1]))
      end
    end
    return mt, checkcap
  end

  it("arithmetic metamethods", function()
    local mt, checkcap = capturingMeta()
    local a = setmetatable({}, mt)
    local b = setmetatable({}, mt)
    assert.Eq(b, b + 5)
    checkcap({ "add", b, 5 })
    assert.Eq(5.2, 5.2 + b)
    checkcap({ "add", 5.2, b })
    assert.Eq(b, b + "5")
    checkcap({ "add", b, "5" })
    assert.Eq(5, 5 + b)
    checkcap({ "add", 5, b })
    assert.Eq("5", "5" + b)
    checkcap({ "add", "5", b })
    b = b - 3
    assert.Eq(mt, getmetatable(b))
    checkcap({ "sub", b, 3 })
    assert.Eq(5, 5 - a)
    checkcap({ "sub", 5, a })
    assert.Eq("5", "5" - a)
    checkcap({ "sub", "5", a })
    assert.Eq(a, a * a)
    checkcap({ "mul", a, a })
    assert.Eq(a, a / 0)
    checkcap({ "div", a, 0 })
    assert.Eq(a, a / 0.0)
    checkcap({ "div", a, 0.0 })
    assert.Eq(a, a % 2)
    checkcap({ "mod", a, 2 })
    assert.Eq(a, a // (1 / 0))
    checkcap({ "idiv", a, 1 / 0 })
    assert.Eq(a, -a)
    checkcap({ "unm", a, a })
    assert.Eq(a, a ^ 4.0)
    checkcap({ "pow", a, 4.0 })
    assert.Eq(a, a ^ "4")
    checkcap({ "pow", a, "4" })
    assert.Eq(4, 4 ^ a)
    checkcap({ "pow", 4, a })
    assert.Eq("4", "4" ^ a)
    checkcap({ "pow", "4", a })
    assert.Eq(a, #a)
    checkcap({ "len", a, a })
  end)

  it("bitwise metamethods", function()
    local mt, checkcap = capturingMeta()
    local a = setmetatable({}, mt)
    assert.Eq(a, a & "hi")
    checkcap({ "band", a, "hi" })
    assert.Eq(10, 10 & a)
    checkcap({ "band", 10, a })
    assert.Eq(a, a | 10)
    checkcap({ "bor", a, 10 })
    assert.Eq(a, a | "hi")
    checkcap({ "bor", a, "hi" })
    assert.Eq("hi", "hi" ~ a)
    checkcap({ "bxor", "hi", a })
    assert.Eq(10, 10 ~ a)
    checkcap({ "bxor", 10, a })
    assert.Eq(a, ~a)
    checkcap({ "bnot", a, a })
    assert.Eq(a, a << 3)
    checkcap({ "shl", a, 3 })
    assert.Eq(1.5, 1.5 >> a)
    checkcap({ "shr", 1.5, a })
  end)

  it("comparison metamethod arguments", function()
    local mt, checkcap = capturingMeta()
    local a = setmetatable({}, mt)
    assert.True(5.0 > a)
    checkcap({ "lt", a, 5.0 })
    assert.True(a >= 10)
    checkcap({ "le", 10, a })
    assert.True(a <= -10.0)
    checkcap({ "le", a, -10.0 })
    assert.True(a < -10)
    checkcap({ "lt", a, -10 })
  end)

  it("rawlen", function()
    local tbl = setmetatable({ 1, 2, 3 }, { __len = function() return 10 end })
    assert.Eq(10, #tbl)
    assert.Eq(3, rawlen(tbl))
    assert.Eq(3, rawlen("abc"))
    assert.False(pcall(rawlen, io.stdin))
    assert.False(pcall(rawlen, 34))
    assert.False(pcall(rawlen))
    assert.Eq(1000, rawlen(string.rep("a", 1000)))
  end)

  local function comparableMeta()
    local mt = {}
    local function val(x)
      if type(x) == "table" then return x.x end
      return x
    end
    mt.__lt = function(a, b, c)
      assert.Nil(c)
      return val(a) < val(b), "dummy"
    end
    mt.__le = function(a, b, c)
      assert.Nil(c)
      return val(a) <= val(b), "dummy"
    end
    mt.__eq = function(a, b, c)
      assert.Nil(c)
      return val(a) == val(b), "dummy"
    end
    return function(x) return setmetatable({ x = x }, mt) end
  end

  it("comparison metamethods", function()
    local Op = comparableMeta()
    local a, b, c = Op(1), Op(2), Op(3)
    assert.True(not (Op(1) < Op(1)) and (Op(1) < Op(2)) and not (Op(2) < Op(1)))
    assert.True(not (1 < Op(1)) and (Op(1) < 2) and not (2 < Op(1)))
    assert.True(not (Op("a") < Op("a")) and (Op("a") < Op("b")) and not (Op("b") < Op("a")))
    assert.True(not ("a" < Op("a")) and (Op("a") < "b") and not (Op("b") < Op("a")))
    assert.True((Op(1) <= Op(1)) and (Op(1) <= Op(2)) and not (Op(2) <= Op(1)))
    assert.True((Op("a") <= Op("a")) and (Op("a") <= Op("b")) and not (Op("b") <= Op("a")))
    assert.True(not (Op(1) > Op(1)) and not (Op(1) > Op(2)) and (Op(2) > Op(1)))
    assert.True(not (Op("a") > Op("a")) and not (Op("a") > Op("b")) and (Op("b") > Op("a")))
    assert.True((Op(1) >= Op(1)) and not (Op(1) >= Op(2)) and (Op(2) >= Op(1)))
    assert.True((1 >= Op(1)) and not (1 >= Op(2)) and (Op(2) >= 1))
    assert.True((Op("a") >= Op("a")) and not (Op("a") >= Op("b")) and (Op("b") >= Op("a")))
    assert.True(("a" >= Op("a")) and not (Op("a") >= "b") and (Op("b") >= Op("a")))
    assert.True(Op(1) == Op(1) and Op(1) ~= Op(2))
    assert.True(Op("a") == Op("a") and Op("a") ~= Op("b"))
    assert.True(a == a and a ~= b)
    assert.True(Op(3) == c)
  end)

  it("eq nil is false", function()
    local x = setmetatable({ 12 }, {
      __eq = function(a, b) return a[1] == b[1] or nil end,
    })
    assert.False(x == { 20 })
    assert.True(x == { 12 })
  end)

  -- setMeta returns constructors for sets ordered by inclusion.
  local function setMeta()
    local mt = {}
    local function rawSet(x)
      local y = {}
      for _, k in pairs(x) do
        y[k] = 1
      end
      return y
    end
    mt.__lt = function(a, b)
      for k in pairs(a) do
        if not b[k] then return false end
        b[k] = nil
      end
      return next(b) ~= nil
    end
    mt.__le = function(a, b)
      for k in pairs(a) do
        if not b[k] then return false end
      end
      return true
    end
    mt.__eq = function(a, b)
      for k in pairs(a) do
        if not b[k] then return false end
        b[k] = nil
      end
      return next(b) == nil
    end
    return function(x) return setmetatable(rawSet(x), mt) end, rawSet, mt
  end

  it("partial order", function()
    local Set = setMeta()
    assert.True(Set({ 1, 2, 3 }) < Set({ 1, 2, 3, 4 }))
    assert.False(Set({ 1, 2, 3, 4 }) < Set({ 1, 2, 3, 4 }))
    assert.True(Set({ 1, 2, 3, 4 }) <= Set({ 1, 2, 3, 4 }))
    assert.True(Set({ 1, 2, 3, 4 }) >= Set({ 1, 2, 3, 4 }))
    assert.False(Set({ 1, 3 }) <= Set({ 3, 5 }))
    assert.False(Set({ 1, 3 }) >= Set({ 3, 5 }))
  end)

  it("set equality", function()
    local Set, rawSet, mt = setMeta()
    local s = Set({ 1, 3, 5 })
    assert.True(s == Set({ 3, 5, 1 }))
    assert.False(rawequal(s, Set({ 3, 5, 1 })))
    assert.True(rawequal(s, s))
    assert.True(Set({ 1, 3, 5, 1 }) == rawSet({ 3, 5, 1 }))
    assert.True(rawSet({ 1, 3, 5, 1 }) == Set({ 3, 5, 1 }))
    assert.True(Set({ 1, 3, 5 }) ~= Set({ 3, 5, 1, 6 }))

    -- '__eq' is not used for table accesses
    mt[Set({ 1, 3, 5 })] = 1
    assert.Nil(mt[Set({ 1, 3, 5 })])
  end)

  it("changing eq metamethod", function()
    local mt = { __eq = true }
    local a = setmetatable({ 10 }, mt)
    local b = setmetatable({ 10 }, mt)
    mt.__eq = nil
    assert.True(a ~= b)
    mt.__eq = function(x, y) return x[1] == y[1] end
    assert.True(a == b)
  end)

  it("concat metamethod", function()
    local A
    local mt = {}
    mt.__concat = function(a, b, c)
      assert.Nil(c)
      if type(a) == "table" then a = a.val end
      if type(b) == "table" then b = b.val end
      if A then return a .. b end
      return setmetatable({ val = a .. b }, mt)
    end
    local c = setmetatable({ val = "c" }, mt)
    local d = setmetatable({ val = "d" }, mt)

    A = true
    assert.Eq("cd", c .. d)
    assert.Eq("0abcdef8g", 0 .. "a" .. "b" .. c .. d .. "e" .. "f" .. (5 + 3) .. "g")

    A = false
    assert.Eq("cdcd", (c .. d .. c .. d).val)
    local x = c .. d
    assert.Eq(mt, getmetatable(x))
    assert.Eq("cd", x.val)
    x = 0 .. "a" .. "b" .. c .. d .. "e" .. "f" .. "g"
    assert.Eq("0abcdefg", x.val)
  end)

  it("concat metamethod with numbers", function()
    local c = {}
    setmetatable(c, {
      __concat = function(a, b)
        assert.True(type(a) == "number" and b == c or type(b) == "number" and a == c)
        return c
      end,
    })
    assert.Eq(c, c .. 5)
    assert.Eq(c, 5 .. c)
    assert.Eq(c, 4 .. c .. 5)
    assert.Eq(c, 4 .. 5 .. 6 .. 7 .. c)
  end)

  it("comparison with different metatables", function()
    local t1 = {}
    local c = setmetatable({}, t1)
    local d = {}
    t1.__eq = function() return true end
    t1.__lt = function() return true end
    t1.__le = function() return false end
    setmetatable(d, t1)
    assert.True(c == d and c < d and not (d <= c))
    local t2 = {}
    t2.__eq = t1.__eq
    t2.__lt = t1.__lt
    setmetatable(d, t2)
    assert.True(c == d and c < d and not (d <= c))
  end)

  it("several levels of call", function()
    local i
    local tt = {
      __call = function(tbl, ...)
        i = i + 1
        if tbl.f then return tbl.f(...) end
        return { ... }
      end,
    }
    local a = setmetatable({}, tt)
    local b = setmetatable({ f = a }, tt)
    local c = setmetatable({ f = b }, tt)
    i = 0
    local x = c(3, 4, 5)
    assert.Eq(3, i)
    assert.Eq({ 3, 4, 5 }, x)
  end)

  it("rawset and rawget extra arguments", function()
    local a = {}
    rawset(a, "x", 1, 2, 3)
    assert.Eq(1, a.x)
    assert.Eq(1, rawget(a, "x", 3))
  end)

  it("loops in delegation", function()
    local a = {}
    setmetatable(a, a)
    a.__index = a
    a.__newindex = a
    assert.False(pcall(function(x, k) return x[k] end, a, 10))
    assert.False(pcall(function(x, k, v) x[k] = v end, a, 10, true))
  end)

  it("new index chain reaches function", function()
    local T, K, V
    local grandparent = {}
    grandparent.__newindex = function(tbl, k, v)
      T, K, V = tbl, k, v
    end
    local parent = {}
    parent.__newindex = parent
    setmetatable(parent, grandparent)
    local child = setmetatable({}, parent)
    child.foo = 10
    assert.Eq(parent, T)
    assert.Eq("foo", K)
    assert.Eq(10, V)
  end)
end)
