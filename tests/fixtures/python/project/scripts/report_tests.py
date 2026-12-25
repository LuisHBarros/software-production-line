"""The test report of this project: writes the result of each test to $PL_TEST_REPORT."""

import os
import traceback
import unittest


class Result(unittest.TextTestResult):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.results = {}

    def startTest(self, test):
        super().startTest(test)
        self.results[test.id()] = "passed"

    def _record_failure(self, test, frames):
        # startTest runs before setUp, so it does not prove that the test itself started.
        # _callSetUp is how unittest calls setUp. Its frame is among these even if setUp is
        # inherited or decorated. The cleanups of a failed setUp still run, so error stays.
        set_up = getattr(getattr(type(test), "_callSetUp", None), "__code__", None)
        in_set_up = any(frame.f_code is set_up for frame, _ in frames)
        broken = in_set_up or self.results.get(test.id()) == "error"
        self.results[test.id()] = "error" if broken else "failed"

    def addError(self, test, err):
        super().addError(test, err)
        # A file that cannot be imported is a test of the loader. If the setup of a class or a
        # module fails, its tests never start.
        if test.id() in self.results and type(test).__module__ != "unittest.loader":
            self._record_failure(test, traceback.walk_tb(err[2]))
        else:
            self.results[test.id()] = "error"

    def addFailure(self, test, err):
        super().addFailure(test, err)
        self._record_failure(test, traceback.walk_tb(err[2]))

    def addSubTest(self, test, subtest, err):
        super().addSubTest(test, subtest, err)
        if err is not None:
            # A subTest catches the error inside setUp, so its traceback does not reach the
            # caller. unittest reports it at once, so the stack of this call does.
            self._record_failure(test, traceback.walk_stack(None))

    def addUnexpectedSuccess(self, test):
        super().addUnexpectedSuccess(test)
        self.results[test.id()] = "failed"

    def addSkip(self, test, reason):
        super().addSkip(test, reason)
        # A skipped cleanup cannot undo an error that prevented the body from running.
        if self.results.get(test.id()) != "error":
            self.results[test.id()] = "skipped"


tests = unittest.defaultTestLoader.discover(".")
results = unittest.TextTestRunner(resultclass=Result).run(tests).results
with open(os.environ["PL_TEST_REPORT"], "w", encoding="utf-8") as report:
    for name, result in results.items():
        report.write(f"{result}\t{name}\n")
    report.write("complete\n")
