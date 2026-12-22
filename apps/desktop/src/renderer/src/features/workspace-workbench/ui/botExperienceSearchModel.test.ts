import assert from "node:assert/strict";
import test from "node:test";
import { reduceBotExperienceSearch } from "./botExperienceSearchModel.ts";

const previousResult = {
  items: [
    {
      id: "previous",
      text: "Humidity threshold is 40%",
      source: "local",
      state: "candidate" as const,
      support: [],
      against: []
    }
  ],
  unavailableSources: ["PersonalAgent"]
};

test("changing the query clears the previous result before another response arrives", () => {
  const previous = reduceBotExperienceSearch(
    { query: "humidity" },
    { type: "resolved", query: "humidity", result: previousResult }
  );
  assert.deepEqual(previous.result, previousResult);

  const next = reduceBotExperienceSearch(previous, {
    type: "queryChanged",
    query: "temperature"
  });
  assert.deepEqual(next, { query: "temperature" });
});

test("a late result for an earlier query cannot replace the current result", () => {
  const currentResult = { items: [], unavailableSources: [] };
  const current = reduceBotExperienceSearch(
    { query: "temperature" },
    { type: "resolved", query: "temperature", result: currentResult }
  );
  const afterLateResponse = reduceBotExperienceSearch(current, {
    type: "resolved",
    query: "humidity",
    result: previousResult
  });
  assert.deepEqual(afterLateResponse, {
    query: "temperature",
    result: currentResult
  });
});
