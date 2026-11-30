import axios from 'axios'

const api = axios.create({
  baseURL: import.meta.env.VITE_API_URL || '/api/v1',
  withCredentials: true, // send httpOnly cookie
  headers: { 'Content-Type': 'application/json' },
})

// Attach JWT from localStorage as Bearer token (fallback for cross-origin dev).
api.interceptors.request.use((config) => {
  const token = localStorage.getItem('livepoll_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// On 401, clear the stored token
api.interceptors.response.use(
  (res) => res,
  (err) => {
    if (err.response?.status === 401) {
      localStorage.removeItem('livepoll_token')
    }
    return Promise.reject(err)
  }
)

export default api
