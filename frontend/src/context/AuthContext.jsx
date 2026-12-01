import { createContext, useContext, useEffect, useState, useCallback } from 'react'
import { getMe, login as apiLogin, logout as apiLogout, signup as apiSignup } from '@/services/polls'

const AuthContext = createContext(null)

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null)
  const [token, setToken] = useState(() => localStorage.getItem('livepoll_token'))
  const [loading, setLoading] = useState(true)

  // On mount, verify stored token if user is not yet loaded
  useEffect(() => {
    if (!token) {
      setLoading(false)
      return
    }
    if (user) {
      setLoading(false)
      return
    }
    getMe()
      .then(setUser)
      .catch(() => {
        localStorage.removeItem('livepoll_token')
        setToken(null)
      })
      .finally(() => setLoading(false))
  }, [token, user])

  const login = useCallback(async (email, password) => {
    const { token: t, user: u } = await apiLogin(email, password)
    localStorage.setItem('livepoll_token', t)
    setToken(t)
    setUser(u)
  }, [])

  const signup = useCallback(async (email, username, password) => {
    const { token: t, user: u } = await apiSignup(email, username, password)
    localStorage.setItem('livepoll_token', t)
    setToken(t)
    setUser(u)
  }, [])

  const logout = useCallback(async () => {
    try {
      await apiLogout()
    } catch {
      // Ignore logout network failures; clear local auth anyway
    }
    localStorage.removeItem('livepoll_token')
    setToken(null)
    setUser(null)
  }, [])

  return (
    <AuthContext.Provider
      value={{
        user,
        token,
        loading,
        login,
        signup,
        logout,
        isAuthenticated: !!user,
      }}
    >
      {children}
    </AuthContext.Provider>
  )
}

export function useAuth() {
  const ctx = useContext(AuthContext)
  if (!ctx) throw new Error('useAuth must be used within AuthProvider')
  return ctx
}
