import api from './api'

// ---- Auth ----

export async function signup(email, username, password) {
  const res = await api.post('/auth/signup', { email, username, password })
  return res.data
}

export async function login(email, password) {
  const res = await api.post('/auth/login', { email, password })
  return res.data
}

export async function logout() {
  await api.post('/auth/logout')
}

export async function getMe() {
  const res = await api.get('/auth/me')
  return res.data.user
}

// ---- Polls ----

export async function createPoll(input) {
  const res = await api.post('/polls', input)
  return res.data.poll
}

export async function getPoll(id) {
  const res = await api.get(`/polls/${id}`)
  return res.data.poll
}

export async function getMyPolls() {
  const res = await api.get('/polls/my')
  return res.data.polls
}

export async function closePoll(id) {
  await api.patch(`/polls/${id}/close`)
}

export async function deletePoll(id) {
  await api.delete(`/polls/${id}`)
}

export async function castVote(pollId, optionIds) {
  const res = await api.post(`/polls/${pollId}/vote`, { option_ids: optionIds })
  return res.data.result
}

export async function downloadPollCSV(pollId) {
  const res = await api.get(`/polls/${pollId}/export`, { responseType: 'blob' })
  const url = window.URL.createObjectURL(new Blob([res.data], { type: 'text/csv;charset=utf-8' }))
  const link = document.createElement('a')
  link.href = url
  link.setAttribute('download', `poll-${pollId}-results.csv`)
  document.body.appendChild(link)
  link.click()
  link.remove()
  window.URL.revokeObjectURL(url)
}
