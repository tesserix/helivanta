import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import assert from 'node:assert/strict';
import test from 'node:test';
const ctx=vm.createContext({});vm.runInContext(readFileSync(new URL('../request.js',import.meta.url),'utf8'),ctx);
function call(uri,method='GET',host='dev.helivanta.app'){return ctx.handler({request:{uri,method,headers:{host:{value:host}},querystring:{state:{value:'synthetic-state'}}}})}
test('only account and login pages are exposed',()=>{assert.equal(call('/login').uri,'/login');assert.equal(call('/account').uri,'/account');assert.equal(call('/patients').headers.location.value,'/account');assert.equal(call('/signup').headers.location.value,'/account')});
test('clinical APIs cannot reach a backend',()=>{assert.equal(call('/api/v1/patients').statusCode,404);assert.equal(call('/api/v1/iam/me/tenant','POST').statusCode,404);assert.equal(call('/api/v1/auth/account','POST').statusCode,404)});
test('API routing preserves state and strips only the public prefix',()=>{const r=call('/api/v1/auth/oidc/callback');assert.equal(r.uri,'/v1/auth/oidc/callback');assert.equal(r.querystring.state.value,'synthetic-state')});
test('empty sign-out posts carry the required Lambda OAC payload digest',()=>{const r=call('/api/v1/auth/account/sign-out','POST');assert.equal(r.uri,'/v1/auth/account/sign-out');assert.equal(r.headers['x-amz-content-sha256'].value,'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855')});
test('alternate hostnames cannot receive account cookies',()=>{assert.equal(call('/login','GET','foreign.example').headers.location.value,'https://dev.helivanta.app/');assert.equal(call('/api/v1/auth/account','GET','foreign.example').statusCode,403)});
