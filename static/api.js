const messages = {
    404: 'Document not found or expired.',
    413: 'Document exceeds the maximum length.',
    429: 'Too many requests. Please try again later.'
};

async function request(path, options = {}) {
    const timeout = AbortSignal.timeout(30000);
    const signal = options.signal ? AbortSignal.any([options.signal, timeout]) : timeout;
    let response, text;
    try {
        response = await fetch(path, {...options, signal});
        text = await response.text();
    } catch (error) {
        if (error.name === 'AbortError') throw error;
        throw new Error(error.name === 'TimeoutError'
            ? 'Request timed out. Please try again.'
            : 'Unable to connect to the server.', {cause: error});
    }
    let data;
    try { data = JSON.parse(text); } catch { /* Error responses may be plain text. */ }
    if (!response.ok) {
        throw new Error(data?.message || messages[response.status] || 'Server error. Please try again.');
    }
    if (!data || typeof data !== 'object') throw new Error('Invalid response from the server.');
    return data;
}

export const getConfig = () => request('/api/config');

export async function loadDocument(key, signal) {
    const data = await request(`/documents/${encodeURIComponent(key)}`, {signal});
    if (typeof data.data !== 'string') throw new Error('Invalid document response.');
    return data.data;
}

export async function saveDocument(text, deleteAfter) {
    const headers = {'Content-Type': 'text/plain; charset=utf-8'};
    if (deleteAfter !== 'never') headers['X-Delete-After'] = deleteAfter;
    const data = await request('/documents', {method: 'POST', headers, body: text});
    if (typeof data.key !== 'string' || !/^[a-zA-Z0-9_-]+$/.test(data.key)) {
        throw new Error('Invalid document key from the server.');
    }
    return data.key;
}
