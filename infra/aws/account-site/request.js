function handler(event) {
  var request = event.request;
  var api = request.uri.indexOf('/api/') === 0;
  var host = request.headers.host ? request.headers.host.value : '';
  function response(status, location) {
    var result = { statusCode: status, headers: { 'cache-control': { value: 'no-store' } } };
    if (location) result.headers.location = { value: location };
    return result;
  }
  if (host !== 'dev.helivanta.app') return response(api ? 403 : 302, api ? undefined : 'https://dev.helivanta.app/');
  if (api) {
    var allowed = {
      '/api/v1/auth/oidc/start': 'GET',
      '/api/v1/auth/oidc/callback': 'GET',
      '/api/v1/auth/account': 'GET',
      '/api/v1/auth/account/sign-out': 'POST',
      '/api/healthz': 'GET',
      '/api/readyz': 'GET'
    };
    if (allowed[request.uri] !== request.method) return response(404);
    if (request.method === 'POST') request.headers['x-amz-content-sha256'] = { value: 'e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855' };
    request.uri = request.uri.substring(4);
    return request;
  }
  if (request.method !== 'GET' && request.method !== 'HEAD') return response(405);
  if (request.uri === '/') return response(302, '/login');
  if (request.uri === '/login' || request.uri === '/account' || request.uri.indexOf('/_next/static/') === 0 || request.uri.indexOf('/brand/') === 0 || request.uri === '/icon.svg' || request.uri === '/favicon.ico' || request.uri === '/robots.txt') return request;
  return response(302, '/account');
}
