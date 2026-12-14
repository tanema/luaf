local ansi = require("term.ansi")
local hooks = require("testing").hooks
local log = {}

describe("testing library", function()
  describe("describe", function()
    setup(function() table.insert(log, "setup") end)
    beforeEach(function(name) table.insert(log, "outer before " .. name) end)
    afterEach(function(name) table.insert(log, "outer after " .. name) end)
    teardown(function() table.insert(log, "teardown") end)

    it(
      "runs setup once then beforeEach",
      function() assert.Eq({ "setup", "outer before runs setup once then beforeEach" }, log) end
    )

    describe("nested", function()
      beforeEach(function(name) table.insert(log, "inner before " .. name) end)

      it("runs parent hooks before child hooks", function()
        assert.Eq("outer before runs parent hooks before child hooks", log[#log - 1])
        assert.Eq("inner before runs parent hooks before child hooks", log[#log])
      end)
    end)

    it("runs in definition order after nested blocks", function()
      assert.Eq("outer after runs parent hooks before child hooks", log[#log - 1])
      assert.Eq("outer before runs in definition order after nested blocks", log[#log])
    end)

    it("keeps builtin assert behaviour when called", function()
      assert.Eq({ 1, "msg", 3 }, { assert(1, "msg", 3) })
      assert.Error(function() assert(false) end, "assertion failed!")
      assert.Error(function() assert(nil, "custom") end, "custom")
      assert.Error(function() assert() end, "bad argument #1 to 'assert'")
      local ok, err = pcall(assert, false, "via pcall")
      assert.False(ok)
      assert.Contains(err, "via pcall")
    end)

    it("reports the caller's position for a failed assert", function()
      local _, err = pcall(function() assert(false) end)
      assert.Contains(err, "testinglib_test.lua:")
    end)

    it("exposes fail as a failure result", function()
      local _, err = pcall(fail, "nope")
      assert.Eq({ type = "fail", msg = "nope" }, err)
    end)

    it("rejects DSL calls while tests are running", function()
      assert.Error(function()
        it("late", function() end)
      end, "cannot be called while tests are running")
      assert.Error(function()
        describe("late", function() end)
      end, "cannot be called while tests are running")
      assert.Error(function()
        beforeEach(function() end)
      end, "cannot be called while tests are running")
    end)
  end)

  describe("second top-level block", function()
    it("is not nested under the first block", function() assert.Eq("teardown", log[#log]) end)
  end)

  describe("test output", function()
    local function capture(fn)
      local buf, origPrint, origWrite = {}, print, io.write
      print = function(...)
        local parts = table.pack(...)
        for i = 1, parts.n do
          parts[i] = tostring(parts[i])
        end
        table.insert(buf, table.concat(parts, "\t") .. "\n")
      end
      io.write = function(...) table.insert(buf, table.concat({ ... })) end
      local ok, err = pcall(fn)
      print, io.write = origPrint, origWrite
      if not ok then error(err, 0) end
      return table.concat(buf)
    end

    local function results()
      return {
        pass = { ["a passes"] = { type = "pass", elapsed = 0 } },
        fail = { ["a fails"] = { type = "fail", msg = "nope", elapsed = 0 } },
        skip = {},
        error = {},
      }
    end

    it("writes no escape codes without color", function()
      local out = hooks({ verbose = true })
      local text = capture(function()
        out.beginSuite({ name = "suite" })
        out.preTest("a fails")
        out.postTest("a fails", { type = "fail", msg = "nope", elapsed = 0 })
        out.done(results(), 0)
      end)
      assert.Nil(string.find(text, "\x1b[", 1, true))
      assert.Contains(text, "1 passed, 1 failed, 0 error(s), 0 skipped.")
    end)

    it("colors result dots by type", function()
      local out = hooks({ color = true })
      assert.Eq(ansi.green("."), capture(function() out.postTest("x", { type = "pass" }) end))
      assert.Eq(ansi.red("F"), capture(function() out.postTest("x", { type = "fail" }) end))
      assert.Eq(ansi.magenta("E"), capture(function() out.postTest("x", { type = "error" }) end))
      assert.Eq(ansi.yellow("S"), capture(function() out.postTest("x", { type = "skip" }) end))
    end)

    it("only colors non-zero counts in the summary", function()
      local text = capture(function() hooks({ color = true }).done(results(), 0) end)
      assert.Contains(text, ansi.green("1 passed") .. ", " .. ansi.red("1 failed") .. ", 0 error(s), 0 skipped.")
      assert.Contains(text, ansi.red("-> a fails"))
    end)

    it("colors the verbose status labels", function()
      local out = hooks({ verbose = true, color = true })
      local text = capture(function() out.postTest("a fails", { type = "fail", elapsed = 0 }) end)
      assert.Contains(text, ansi.red("FAIL"))
    end)
  end)
end)
