"""The test report of this project: writes the result of each test to $PL_TEST_REPORT."""

import os
import unittest


class Result(unittest.TextTestResult):
    def __init__(self, *args, **kwargs):
        super().__init__(*args, **kwargs)
        self.results = {}

    def startTest(self, test):
        super().startTest(test)
        self.results[test.id()] = "passed"

    def addError(self, test, err):
        super().addError(test, err)
        # A file that cannot be imported is a test of the loader. If the setup of a class or a
        # module fails, its tests never start.
        started = test.id() in self.results and type(test).__module__ != "unittest.loader"
        self.results[test.id()] = "failed" if started else "error"

    def addFailure(self, test, err):
        super().addFailure(test, err)
        self.results[test.id()] = "failed"

    def addSubTest(self, test, subtest, err):
        super().addSubTest(test, subtest, err)
        if err is not None:
            self.results[test.id()] = "failed"

    def addUnexpectedSuccess(self, test):
        super().addUnexpectedSuccess(test)
        self.results[test.id()] = "failed"

    def addSkip(self, test, reason):
        super().addSkip(test, reason)
        self.results[test.id()] = "skipped"


tests = unittest.defaultTestLoader.discover(".")
results = unittest.TextTestRunner(resultclass=Result).run(tests).results
with open(os.environ["PL_TEST_REPORT"], "w", encoding="utf-8") as report:
    for name, result in results.items():
        report.write(f"{result}\t{name}\n")
    report.write("complete\n")
