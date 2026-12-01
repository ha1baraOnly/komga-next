import { describe, expect, it } from 'vitest'

import { joinUrlPath, normalizeBase, resolveUrls, stripTrailingSlash } from './urls'

describe('normalizeBase', () => {
  it('defaults empty values to the root base', () => {
    expect(normalizeBase(undefined)).toBe('/')
    expect(normalizeBase('')).toBe('/')
    expect(normalizeBase('   ')).toBe('/')
  })

  it('adds leading and trailing slashes', () => {
    expect(normalizeBase('komga')).toBe('/komga/')
    expect(normalizeBase('/komga/')).toBe('/komga/')
    expect(normalizeBase('/komga')).toBe('/komga/')
  })
})

describe('stripTrailingSlash', () => {
  it('removes only one trailing slash', () => {
    expect(stripTrailingSlash('http://example.test/komga/')).toBe('http://example.test/komga')
    expect(stripTrailingSlash('/')).toBe('')
    expect(stripTrailingSlash('/komga')).toBe('/komga')
  })
})

describe('joinUrlPath', () => {
  it('keeps same-origin API paths relative', () => {
    expect(joinUrlPath('', '/api/v1/claim')).toBe('/api/v1/claim')
    expect(joinUrlPath('', 'api/v1/claim')).toBe('/api/v1/claim')
  })

  it('joins absolute origins without duplicating slashes', () => {
    expect(joinUrlPath('https://example.test/komga/', '/api/v1/claim')).toBe('https://example.test/komga/api/v1/claim')
  })
})

describe('resolveUrls', () => {
  it('uses the Vite proxy in development', () => {
    const result = resolveUrls({ dev: true, origin: 'http://localhost:8081', resourceBaseUrl: '/' })
    expect(result.base).toBe('/')
    expect(result.apiOriginNoSlash).toBe('')
    expect(result.apiOrigin).toBe('/')
  })

  it('prefixes production requests with the deployment base', () => {
    const result = resolveUrls({ origin: 'https://example.test', resourceBaseUrl: '/komga/' })
    expect(result.base).toBe('/komga/')
    expect(result.baseNoSlash).toBe('/komga')
    expect(result.apiOriginNoSlash).toBe('https://example.test/komga')
    expect(result.apiOrigin).toBe('https://example.test/komga/')
  })

  it('honours an absolute API override', () => {
    const result = resolveUrls({
      origin: 'https://example.test',
      resourceBaseUrl: '/ui/',
      apiUrl: 'https://api.example.test/',
    })
    expect(result.apiOriginNoSlash).toBe('https://api.example.test')
  })

  it('reports the root router basename explicitly', () => {
    expect(resolveUrls({ resourceBaseUrl: '/' }).baseNoSlash).toBe('/')
  })
})
