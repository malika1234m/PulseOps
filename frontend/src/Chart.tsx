import { Activity } from 'lucide-react'
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { type Point } from './api'
import { date } from './ui'

export default function Chart({ points, uptime = false }: { points: Point[]; uptime?: boolean }) {
  const field = uptime ? 'uptime' : 'latency_ms'
  if (!points.some((point) => point[field] != null))
    return (
      <div className="chart-empty">
        <Activity size={27} />
        <span>Waiting for check data</span>
      </div>
    )
  return (
    <div className="chart">
      <ResponsiveContainer width="100%" height="100%">
        <LineChart data={points} margin={{ top: 15, right: 14, bottom: 0, left: 3 }}>
          <CartesianGrid stroke="#27272a" vertical={false} strokeDasharray="4 6" />
          <XAxis
            dataKey="at"
            stroke="#a1a1aa"
            axisLine={false}
            tickLine={false}
            minTickGap={35}
            tickFormatter={(value) =>
              new Date(value).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })
            }
            tick={{ fontSize: 11 }}
          />
          <YAxis
            width={48}
            stroke="#a1a1aa"
            axisLine={false}
            tickLine={false}
            domain={uptime ? [0, 100] : [0, 'auto']}
            tick={{ fontSize: 11 }}
            tickFormatter={(value) => `${value}${uptime ? '%' : 'ms'}`}
          />
          <Tooltip
            labelFormatter={(value) => date(String(value))}
            contentStyle={{ background: '#17171a', border: '1px solid #343439', borderRadius: 8 }}
            itemStyle={{ color: '#58dfac' }}
          />
          <Line
            type="monotone"
            dataKey={field}
            name={uptime ? 'Uptime (%)' : 'Response (ms)'}
            stroke="#34d399"
            strokeWidth={2}
            dot={points.length < 3}
            activeDot={{ r: 4 }}
            isAnimationActive={false}
          />
        </LineChart>
      </ResponsiveContainer>
    </div>
  )
}
