import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { readFile, appendFile } from 'node:fs/promises';
import { pathToFileURL } from 'node:url';
import { promisify } from 'node:util';

const execute = promisify(execFile);
const account = '737498657979';
const region = 'ap-south-1';
const integer = value => Number.isSafeInteger(value) && value >= 0 && value <= 1000;

function validateConfig(config) {
  assert.ok(['mark8ly', 'roamie', 'helivanta', 'homechef'].includes(config.product), 'Unsupported product');
  assert.equal(config.account, account, 'Only the development account is allowed');
  assert.equal(config.region, region, 'Only the development region is allowed');
  assert.ok(config.lambdaPrefixes.length > 0);
  assert.ok(config.lambdaPrefixes.every(prefix => prefix.startsWith(`${config.product}-development-`)));
  assert.ok(config.services.every(service => (service.cluster === `${config.product}-development` || service.cluster.startsWith(`${config.product}-development-`))
    && /^[A-Za-z][A-Za-z0-9-]*$/.test(service.service)));
}

function validateSnapshot(snapshot, config) {
  assert.equal(snapshot.version, 1, 'Unsupported recovery snapshot');
  for (const key of ['product', 'account', 'region']) assert.equal(snapshot[key], config[key], 'Foreign recovery snapshot');
  assert.ok(['stopping', 'stopped', 'starting', 'running'].includes(snapshot.phase), 'Invalid recovery phase');
  assert.ok(Array.isArray(snapshot.functions) && snapshot.functions.length > 0);
  assert.equal(new Set(snapshot.functions.map(fn => fn.name)).size, snapshot.functions.length);
  for (const fn of snapshot.functions) {
    assert.ok(config.lambdaPrefixes.some(prefix => fn.name.startsWith(prefix)), 'Foreign Lambda in snapshot');
    assert.ok(fn.reserved === null || integer(fn.reserved), 'Invalid saved Lambda reservation');
  }
  assert.ok(config.lambdaPrefixes.every(prefix => snapshot.functions.some(fn => fn.name.startsWith(prefix))));
  assert.equal(snapshot.services.length, config.services.length, 'Incomplete ECS snapshot');
  for (const [index, service] of snapshot.services.entries()) {
    assert.equal(service.cluster, config.services[index].cluster, 'Foreign ECS cluster');
    assert.equal(service.service, config.services[index].service, 'Foreign ECS service');
    assert.equal(service.desiredCount, 1, 'Unexpected saved ECS capacity');
    if (service.scaling !== null) {
      assert.ok(integer(service.scaling.MinCapacity) && integer(service.scaling.MaxCapacity));
      assert.ok(service.scaling.MaxCapacity >= service.scaling.MinCapacity);
      for (const key of ['DynamicScalingInSuspended', 'DynamicScalingOutSuspended', 'ScheduledScalingSuspended']) {
        assert.equal(typeof service.scaling.SuspendedState[key], 'boolean');
      }
    }
  }
}

async function ownedFunction(aws, config, name) {
  const resource = `arn:aws:lambda:${region}:${account}:function:${name}`;
  const { Tags: tags } = await aws('lambda', 'list-tags', { Resource: resource });
  assert.ok((tags['sst:app'] === config.product && tags['sst:stage'] === 'development')
    || (tags.product === config.product && tags.environment === 'development'), 'Lambda ownership does not match');
}

async function inventory(aws, config) {
  const listing = await aws('lambda', 'list-functions', {}, '{Functions:Functions[].{FunctionName:FunctionName}}');
  const functions = [];
  for (const { FunctionName: name } of listing.Functions) {
    if (!config.lambdaPrefixes.some(prefix => name.startsWith(prefix))) continue;
    await ownedFunction(aws, config, name);
    const current = await aws('lambda', 'get-function-concurrency', { FunctionName: name });
    functions.push({ name, reserved: current.ReservedConcurrentExecutions ?? null });
  }
  const services = [];
  for (const target of config.services) {
    const response = await aws('ecs', 'describe-services', { cluster: target.cluster, services: [target.service] });
    assert.equal(response.failures?.length ?? 0, 0, 'ECS service lookup failed');
    assert.equal(response.services.length, 1, 'ECS service must exist');
    const service = response.services[0];
    assert.equal(service.status, 'ACTIVE');
    assert.ok(service.deployments.every(deployment => deployment.rolloutState === 'COMPLETED'), 'Wait for the active deployment to finish');
    assert.ok(service.desiredCount === 0 || service.desiredCount === 1, 'Unexpected ECS capacity');
    const scaling = await aws('application-autoscaling', 'describe-scalable-targets', {
      ServiceNamespace: 'ecs', ResourceIds: [`service/${target.cluster}/${target.service}`], ScalableDimension: 'ecs:service:DesiredCount',
    });
    assert.ok(scaling.ScalableTargets.length <= 1);
    const original = scaling.ScalableTargets[0];
    services.push({ ...target, desiredCount: 1, scaling: original ? {
      MinCapacity: original.MinCapacity, MaxCapacity: original.MaxCapacity,
      SuspendedState: original.SuspendedState ?? { DynamicScalingInSuspended: false, DynamicScalingOutSuspended: false, ScheduledScalingSuspended: false },
    } : null });
  }
  const snapshot = { version: 1, product: config.product, account, region, phase: 'stopping', functions, services };
  validateSnapshot(snapshot, config);
  return snapshot;
}

async function scale(aws, services, action) {
  for (const service of services) {
    if (service.scaling !== null) {
      await aws('application-autoscaling', 'register-scalable-target', {
        ServiceNamespace: 'ecs', ResourceId: `service/${service.cluster}/${service.service}`, ScalableDimension: 'ecs:service:DesiredCount',
        ...(action === 'start' ? service.scaling : {
          MinCapacity: 0, MaxCapacity: 0,
          SuspendedState: { DynamicScalingInSuspended: true, DynamicScalingOutSuspended: true, ScheduledScalingSuspended: true },
        }),
      });
    }
    await aws('ecs', 'update-service', { cluster: service.cluster, service: service.service, desiredCount: action === 'start' ? service.desiredCount : 0 });
  }
  await Promise.all(services.map(service => aws('ecs', 'wait-services-stable', { cluster: service.cluster, services: [service.service] })));
  for (const service of services) {
    const result = await aws('ecs', 'describe-services', { cluster: service.cluster, services: [service.service] });
    assert.equal(result.failures?.length ?? 0, 0);
    const current = result.services[0];
    const count = action === 'start' ? service.desiredCount : 0;
    assert.equal(current.desiredCount, count);
    assert.equal(current.runningCount, count);
    assert.equal(current.pendingCount, 0);
  }
}

async function throttle(aws, config, functions, action) {
  let deleted = 0;
  for (const fn of functions) {
    try {
      await ownedFunction(aws, config, fn.name);
    } catch (error) {
      if (action !== 'start' || error.code !== 'ResourceNotFoundException') throw error;
      deleted++;
      continue;
    }
    const reserved = action === 'stop' ? 0 : fn.reserved;
    await aws('lambda', reserved === null ? 'delete-function-concurrency' : 'put-function-concurrency', {
      FunctionName: fn.name, ...(reserved === null ? {} : { ReservedConcurrentExecutions: reserved }),
    });
    const current = await aws('lambda', 'get-function-concurrency', { FunctionName: fn.name });
    assert.equal(current.ReservedConcurrentExecutions ?? null, reserved, 'Lambda concurrency did not converge');
  }
  return deleted;
}

// GitHub may deliver schedules hours late; never turn development off during the day.
export function scheduledStopAllowed(now = new Date()) {
  const hour = Number(new Intl.DateTimeFormat('en-AU', { timeZone: 'Australia/Sydney', hour: 'numeric', hourCycle: 'h23' }).format(now));
  return hour >= 1 && hour < 7;
}

export async function control({ action, config, aws, scheduled = false, now = () => new Date() }) {
  assert.ok(['start', 'stop', 'status'].includes(action), 'Invalid action');
  validateConfig(config);
  if (action === 'stop' && scheduled && !scheduledStopAllowed(now())) {
    return { product: config.product, changed: false, skipped: true, reason: 'Outside 1 AM–7 AM Australia/Sydney' };
  }
  assert.equal((await aws('sts', 'get-caller-identity')).Account, account, 'Wrong AWS account');
  const name = `/platform/development-runtime/${config.product}`;
  let snapshot = null;
  try {
    const response = await aws('ssm', 'get-parameter', { Name: name, WithDecryption: false });
    assert.equal(response.Parameter.Type, 'String');
    snapshot = JSON.parse(response.Parameter.Value);
    validateSnapshot(snapshot, config);
  } catch (error) {
    if (error.code !== 'ParameterNotFound') throw error;
  }
  if (action === 'status') {
    const observed = await inventory(aws, config);
    const services = [];
    for (const service of config.services) {
      const result = await aws('ecs', 'describe-services', { cluster: service.cluster, services: [service.service] });
      const current = result.services[0];
      services.push({ ...service, desired: current.desiredCount, running: current.runningCount, pending: current.pendingCount });
    }
    return { product: config.product, checkpoint: snapshot?.phase ?? 'unmanaged', functions: observed.functions, services };
  }
  if (action === 'start' && (!snapshot || snapshot.phase === 'running')) {
    return { product: config.product, managedState: snapshot?.phase ?? 'unmanaged', changed: false };
  }
  const save = async value => {
    const json = JSON.stringify(value);
    assert.ok(Buffer.byteLength(json) <= 4096, 'Recovery snapshot exceeds the standard parameter limit');
    await aws('ssm', 'put-parameter', { Name: name, Type: 'String', Value: json, Overwrite: true });
  };
  let deletedFunctionsSkipped = 0;
  if (action === 'stop') {
    const current = await inventory(aws, config);
    if (scheduled && !scheduledStopAllowed(now())) {
      return { product: config.product, changed: false, skipped: true, reason: 'Outside 1 AM–7 AM Australia/Sydney' };
    }
    if (snapshot && snapshot.phase !== 'running') {
      const original = new Map(snapshot.functions.map(fn => [fn.name, fn]));
      current.functions = current.functions.map(fn => original.get(fn.name) ?? fn);
      current.services = snapshot.services;
    }
    snapshot = current;
    await save(snapshot);
    deletedFunctionsSkipped = await throttle(aws, config, snapshot.functions, action);
    await scale(aws, snapshot.services, action);
    snapshot.phase = 'stopped';
    await save(snapshot);
  } else {
    snapshot.phase = 'starting';
    await save(snapshot);
    await scale(aws, snapshot.services, action);
    deletedFunctionsSkipped = await throttle(aws, config, snapshot.functions, action);
    snapshot.phase = 'running';
    await save(snapshot);
  }
  return { product: config.product, managedState: snapshot.phase, lambdaFunctions: snapshot.functions.length - deletedFunctionsSkipped, deletedFunctionsSkipped, ecsServices: snapshot.services.length, changed: true };
}

export function awsCli(config) {
  return async (service, operation, input = {}, query) => {
    const args = ['--region', config.region, '--no-cli-pager', service];
    if (operation === 'wait-services-stable') {
      args.push('wait', 'services-stable', '--cluster', input.cluster, '--services', ...input.services);
    } else {
      args.push(operation, '--cli-input-json', JSON.stringify(input), '--output', 'json');
      if (query) args.push('--query', query);
    }
    try {
      const { stdout } = await execute('aws', args, { timeout: 660_000, maxBuffer: 8 * 1024 * 1024 });
      return stdout.trim() ? JSON.parse(stdout) : {};
    } catch (error) {
      const code = /\((\w+)\) when calling/.exec(error.stderr ?? '')?.[1] ?? 'AwsCommandFailed';
      throw Object.assign(new Error(`${service} ${operation} failed (${code}); recovery state is retained. Retry the same workflow action after resolving the AWS error.`), { code });
    }
  };
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    const config = JSON.parse(await readFile(new URL('../dev-runtime.json', import.meta.url), 'utf8'));
    const result = await control({ action: process.argv[2], config, aws: awsCli(config), scheduled: process.env.SCHEDULED === 'true' });
    const summary = `${JSON.stringify(result, null, 2)}\n`;
    process.stdout.write(summary);
    if (process.env.GITHUB_STEP_SUMMARY) await appendFile(process.env.GITHUB_STEP_SUMMARY, `\n\`\`\`json\n${summary}\`\`\`\n`);
  } catch (error) {
    process.stderr.write(`${error.message}\n`);
    process.exitCode = 1;
  }
}
