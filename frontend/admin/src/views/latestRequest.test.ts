import test from "node:test";
import assert from "node:assert/strict";
import { effectScope, ref, reactive } from "vue";
import { applyPageResult, useLatestRequest, usePaginationHandlers } from "./latestRequest.ts";

function deferred<T>() {
  let resolve!: (val: T) => void;
  let reject!: (err: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

test("useLatestRequest ignores stale responses and stale errors", async () => {
  const loading = ref(false);
  const run = useLatestRequest(loading);
  const result = ref("");

  const first = deferred<string>();
  const second = deferred<string>();

  const p1 = run(() => first.promise, val => {
    result.value = val;
  });
  assert.equal(loading.value, true);

  const p2 = run(() => second.promise, val => {
    result.value = val;
  });

  second.resolve("second");
  await p2;
  assert.equal(result.value, "second");
  assert.equal(loading.value, false);

  first.resolve("first");
  await p1;
  assert.equal(result.value, "second");
  assert.equal(loading.value, false);
});

test("useLatestRequest stops applying after scope disposal", async () => {
  const loading = ref(false);
  const result = ref("init");
  const pending = deferred<string>();

  const scope = effectScope();
  let runPromise!: Promise<void>;
  scope.run(() => {
    const run = useLatestRequest(loading);
    runPromise = run(() => pending.promise, val => {
      result.value = val;
    });
  });

  scope.stop();
  pending.resolve("late");
  await runPromise;
  assert.equal(result.value, "init");
});

test("applyPageResult and usePaginationHandlers update pagination consistently", () => {
  const dataList = ref<string[]>([]);
  const pagination = reactive({ total: 0, pageSize: 10, currentPage: 2, background: true });
  applyPageResult(pagination, { data: { list: ["a", "b"] }, total: 25, pageSize: 20, currentPage: 2 }, dataList);
  assert.deepEqual(dataList.value, ["a", "b"]);
  assert.equal(pagination.total, 25);
  assert.equal(pagination.pageSize, 20);

  let searched = 0;
  const { handleSizeChange, handleCurrentChange } = usePaginationHandlers(pagination, () => {
    searched++;
  });
  handleSizeChange(50);
  assert.equal(pagination.currentPage, 1);
  assert.equal(pagination.pageSize, 50);
  assert.equal(searched, 1);

  handleCurrentChange(3);
  assert.equal(pagination.currentPage, 3);
  assert.equal(searched, 2);
});
