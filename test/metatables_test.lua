describe("metatables", function()
  local metaTbl = {}

  metaTbl.__add = function(lval, rval) return lval.val + rval.val end

  metaTbl.__eq = function(lval, rval) return lval.val == rval.val end

  metaTbl.__le = function(lval, rval) return lval.val < rval.val end

  metaTbl.__index = function() return "goop" end

  it("meta methods", function()
    local foo = setmetatable({ val = 22 }, metaTbl)
    local bar = setmetatable({ val = 77 }, metaTbl)
    assert.Eq(99, (foo + bar), foo + bar)
    assert.NotEq(foo, bar)
    assert.True(foo <= bar)
    assert.Eq(foo.nother, "goop")

    local cache = {}
    local indmt = {}
    indmt.__newindex = cache
    local baz = setmetatable({}, indmt)
    baz.foo = true
    assert.True(cache.foo)

    local didCall = false
    local callmt = {
      __call = function() didCall = true end,
    }
    local callme = setmetatable({}, callmt)
    callme()
    assert.True(didCall, "didCall")
  end)

  it("format to string", function()
    local m = setmetatable({}, {
      __tostring = function() return "hello" end,
      __name = "hi",
    })
    assert.Eq(string.format("%s %.10s", m, m), "hello hello")
    getmetatable(m).__tostring = nil -- will use '__name' from now on
    assert.Eq(string.format("%.4s", m), "hi")

    getmetatable(m).__tostring = function() return {} end
    assert.Error(function() print(tostring(m)) end, "'__tostring' must return a string")
  end)

  it("new index receives value", function()
    local got = {}
    local tbl = setmetatable({}, {
      __newindex = function(_, k, v) got[k] = v end,
    })
    local value = "assigned"
    tbl.key = value
    tbl[1] = 42
    assert.Eq({ key = "assigned", [1] = 42 }, got)
  end)
end)
