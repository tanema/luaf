describe("pkg lib", function()
  it("require", function()
    assert.Eq(string, require("string"))
    assert.Eq(require("math"), math)
    assert.Eq(require("table"), table)
    assert.Eq(require("io"), io)
    assert.Eq(require("os"), os)
    assert.Eq(require("coroutine"), coroutine)
  end)

  it("package attributes", function()
    assert.Eq(type(package.path), "string")
    assert.Eq(type(package.loaded), "table")
    assert.Eq(type(package.config), "string")
  end)

  it("change package path", function()
    local oldpath = package.path
    package.path = {}
    assert.Error(function() require("no-such-file") end, 'module "no%-such%-file" not found')
    package.path = oldpath
  end)
end)
