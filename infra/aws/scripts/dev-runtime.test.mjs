import assert from 'node:assert/strict';
import test from 'node:test';
import { control } from './dev-runtime.mjs';

const config = {
  product: 'mark8ly', account: '737498657979', region: 'ap-south-1',
  lambdaPrefixes: ['mark8ly-development-Api'],
  services: [{ cluster: 'mark8ly-development-ClusterCluster-test', service: 'Backend' }],
};

function fixture() {
  const functions = new Map([
    ['mark8ly-development-ApiReserved', 2],
    ['mark8ly-development-ApiUnreserved', null],
    ['mark8ly-development-MailHelper', null],
    ['roamie-development-api', 2],
  ]);
  const state = { account: config.account, functions, desired: 1, running: 1, snapshot: null,
    scaling: { MinCapacity: 1, MaxCapacity: 3, SuspendedState: { DynamicScalingInSuspended: false, DynamicScalingOutSuspended: true, ScheduledScalingSuspended: false } },
    calls: [], fail: null };
  state.aws = async (service, operation, input = {}) => {
    state.calls.push({ service, operation, input: structuredClone(input) });
    if (state.fail === operation) throw new Error('Synthetic AWS failure');
    switch (`${service}:${operation}`) {
      case 'sts:get-caller-identity': return { Account: state.account };
      case 'ssm:get-parameter':
        if (state.snapshot === null) throw Object.assign(new Error('Missing'), { code: 'ParameterNotFound' });
        return { Parameter: { Type: 'String', Value: JSON.stringify(state.snapshot) } };
      case 'ssm:put-parameter': state.snapshot = JSON.parse(input.Value); return {};
      case 'lambda:list-functions': return { Functions: [...functions.keys()].map(FunctionName => ({ FunctionName })) };
      case 'lambda:list-tags':
        if (!functions.has(input.Resource.split(':function:')[1])) throw Object.assign(new Error('Deleted'), { code: 'ResourceNotFoundException' });
        return { Tags: { 'sst:app': input.Resource.includes('roamie') ? 'roamie' : 'mark8ly', 'sst:stage': 'development' } };
      case 'lambda:get-function-concurrency': return functions.get(input.FunctionName) === null ? {} : { ReservedConcurrentExecutions: functions.get(input.FunctionName) };
      case 'lambda:put-function-concurrency': functions.set(input.FunctionName, input.ReservedConcurrentExecutions); return {};
      case 'lambda:delete-function-concurrency': functions.set(input.FunctionName, null); return {};
      case 'ecs:describe-services': return { failures: [], services: [{ serviceName: 'Backend', status: 'ACTIVE', desiredCount: state.desired, runningCount: state.running, pendingCount: 0, deployments: [{ rolloutState: 'COMPLETED' }] }] };
      case 'ecs:update-service': state.desired = input.desiredCount; state.running = input.desiredCount; return {};
      case 'ecs:wait-services-stable': return {};
      case 'application-autoscaling:describe-scalable-targets': return { ScalableTargets: [{ ResourceId: `service/${config.services[0].cluster}/Backend`, ...structuredClone(state.scaling) }] };
      case 'application-autoscaling:register-scalable-target': state.scaling = { MinCapacity: input.MinCapacity, MaxCapacity: input.MaxCapacity, SuspendedState: input.SuspendedState }; return {};
      default: throw new Error(`Unexpected operation ${service}:${operation}`);
    }
  };
  return state;
}

const mutate = new Set(['put-parameter', 'put-function-concurrency', 'delete-function-concurrency', 'update-service', 'register-scalable-target']);
const writes = state => state.calls.filter(call => mutate.has(call.operation));

test('stop saves original limits before writes, pauses autoscaling and preserves other workloads', async () => {
  const f = fixture();
  await control({ action: 'stop', config, aws: f.aws });
  assert.equal(writes(f)[0].operation, 'put-parameter');
  assert.equal(f.snapshot.phase, 'stopped');
  assert.equal(f.snapshot.functions.find(fn => fn.name.endsWith('Reserved')).reserved, 2);
  assert.equal(f.snapshot.functions.find(fn => fn.name.endsWith('Unreserved')).reserved, null);
  assert.equal(f.functions.get('mark8ly-development-ApiReserved'), 0);
  assert.equal(f.functions.get('mark8ly-development-MailHelper'), null);
  assert.equal(f.functions.get('roamie-development-api'), 2);
  assert.equal(f.desired, 0);
  assert.equal(f.scaling.MaxCapacity, 0);
  assert.equal(f.scaling.SuspendedState.DynamicScalingOutSuspended, true);
});

test('repeated stop retains the first recovery snapshot', async () => {
  const f = fixture();
  await control({ action: 'stop', config, aws: f.aws });
  const snapshot = structuredClone(f.snapshot);
  await control({ action: 'stop', config, aws: f.aws });
  assert.deepEqual(f.snapshot, snapshot);
});

test('start restores exact Lambda reservations and autoscaling limits after ECS is stable', async () => {
  const f = fixture();
  const scaling = structuredClone(f.scaling);
  await control({ action: 'stop', config, aws: f.aws });
  f.calls = [];
  await control({ action: 'start', config, aws: f.aws });
  assert.equal(f.functions.get('mark8ly-development-ApiReserved'), 2);
  assert.equal(f.functions.get('mark8ly-development-ApiUnreserved'), null);
  assert.equal(f.desired, 1);
  assert.deepEqual(f.scaling, scaling);
  assert.equal(f.snapshot.phase, 'running');
  const stable = f.calls.findIndex(c => c.operation === 'wait-services-stable');
  assert.ok(stable < f.calls.findIndex(c => c.operation === 'put-function-concurrency'));
  f.calls = [];
  await control({ action: 'start', config, aws: f.aws });
  assert.deepEqual(writes(f), []);
});

test('status is read-only and start without a saved stop does not guess Lambda limits', async () => {
  const f = fixture();
  await control({ action: 'status', config, aws: f.aws });
  await control({ action: 'start', config, aws: f.aws });
  assert.deepEqual(writes(f), []);
});

test('refuses the wrong account and invalid actions before any mutation', async () => {
  const f = fixture();
  f.account = '838547582458';
  await assert.rejects(control({ action: 'stop', config, aws: f.aws }), /account/i);
  assert.deepEqual(writes(f), []);
  await assert.rejects(control({ action: 'delete', config, aws: f.aws }), /action/i);
});

test('rejects a foreign or corrupted recovery snapshot before restoring anything', async () => {
  for (const change of [s => { s.product = 'roamie'; }, s => { s.functions[0].name = 'roamie-development-api'; }, s => { s.services[0].cluster = 'production'; }, s => { s.functions[0].reserved = -1; }]) {
    const f = fixture();
    await control({ action: 'stop', config, aws: f.aws });
    change(f.snapshot);
    f.calls = [];
    await assert.rejects(control({ action: 'start', config, aws: f.aws }));
    assert.deepEqual(writes(f), []);
  }
});

test('failed stop preserves recovery state and can be retried without losing limits', async () => {
  const f = fixture();
  f.fail = 'update-service';
  await assert.rejects(control({ action: 'stop', config, aws: f.aws }), /Synthetic/);
  assert.equal(f.snapshot.phase, 'stopping');
  assert.equal(f.snapshot.functions[0].reserved, 2);
  f.fail = null;
  await control({ action: 'stop', config, aws: f.aws });
  await control({ action: 'start', config, aws: f.aws });
  assert.equal(f.functions.get('mark8ly-development-ApiReserved'), 2);
});

test('snapshot persistence failure prevents all workload changes', async () => {
  const f = fixture();
  f.fail = 'put-parameter';
  await assert.rejects(control({ action: 'stop', config, aws: f.aws }), /Synthetic/);
  assert.equal(f.desired, 1);
  assert.equal(f.functions.get('mark8ly-development-ApiReserved'), 2);
});

test('failed start retains the original snapshot and can be retried', async () => {
  const f = fixture();
  await control({ action: 'stop', config, aws: f.aws });
  f.fail = 'put-function-concurrency';
  await assert.rejects(control({ action: 'start', config, aws: f.aws }), /Synthetic/);
  assert.equal(f.snapshot.phase, 'starting');
  assert.equal(f.snapshot.functions[0].reserved, 2);
  f.fail = null;
  await control({ action: 'start', config, aws: f.aws });
  assert.equal(f.snapshot.phase, 'running');
  assert.equal(f.functions.get('mark8ly-development-ApiReserved'), 2);
});

test('a subsequent stop captures replacement functions without replacing original limits', async () => {
  const f = fixture();
  await control({ action: 'stop', config, aws: f.aws });
  f.functions.set('mark8ly-development-ApiNew', 3);
  await control({ action: 'stop', config, aws: f.aws });
  assert.equal(f.functions.get('mark8ly-development-ApiNew'), 0);
  await control({ action: 'start', config, aws: f.aws });
  assert.equal(f.functions.get('mark8ly-development-ApiNew'), 3);
  assert.equal(f.functions.get('mark8ly-development-ApiReserved'), 2);
});

test('start skips functions deleted by a later deploy and restores remaining functions', async () => {
  const f = fixture();
  await control({ action: 'stop', config, aws: f.aws });
  f.functions.delete('mark8ly-development-ApiUnreserved');
  const result = await control({ action: 'start', config, aws: f.aws });
  assert.equal(result.deletedFunctionsSkipped, 1);
  assert.equal(f.functions.get('mark8ly-development-ApiReserved'), 2);
  assert.equal(f.snapshot.phase, 'running');
});
