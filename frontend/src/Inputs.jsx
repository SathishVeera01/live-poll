import React, { useState, useLayoutEffect, useRef } from 'react'
import {
  DndContext,
  closestCenter,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
} from '@dnd-kit/core'
import {
  SortableContext,
  sortableKeyboardCoordinates,
  useSortable,
  verticalListSortingStrategy,
  arrayMove,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'

export function Rating({ poll, selection, select }) {
  const [hover, preview] = useState(0)
  const value = selection ? selection.charCodeAt(0) - 64 : 0
  return (
    <div className="rating8">
      <div className="stars8" onMouseLeave={() => preview(0)}>
        {poll.options.map((o, i) => (
          <label
            key={o.id}
            onMouseEnter={() => preview(i + 1)}
            className={i < (hover || value) ? 'lit' : ''}
          >
            <input
              type="radio"
              name="stars"
              aria-label={i + 1 + ' out of 5'}
              checked={selection === o.id}
              onChange={() => select(o.id)}
            />
            <span aria-hidden="true">★</span>
          </label>
        ))}
      </div>
      <div className="line">
        <span>{poll.rules.low || '1 star'}</span>
        <span>{poll.rules.high || '5 stars'}</span>
      </div>
      <b aria-live="polite">{value ? value + ' out of 5' : 'Select your rating'}</b>
    </div>
  )
}
function Row({ o, index, move, last, remove, disabled }) {
  const { attributes, listeners, setNodeRef, transform, transition, isDragging } = useSortable({
    id: o.id,
    disabled,
  })
  return (
    <div
      ref={setNodeRef}
      className="rankRow"
      style={{
        transform: CSS.Transform.toString(transform),
        transition,
        zIndex: isDragging ? 3 : 1,
        boxShadow: isDragging ? '0 10px 24px #25294d30' : '',
      }}
    >
      <button
        type="button"
        className="handle"
        {...attributes}
        {...listeners}
        aria-label={'Drag ' + o.label}
      >
        ⠿
      </button>
      <strong>{index + 1}</strong>
      <span>{o.label}</span>
      <button
        type="button"
        disabled={!index}
        onClick={() => move(index, index - 1)}
        aria-label={'Move ' + o.label + ' up'}
      >
        ↑
      </button>
      <button
        type="button"
        disabled={last}
        onClick={() => move(index, index + 1)}
        aria-label={'Move ' + o.label + ' down'}
      >
        ↓
      </button>
      <button type="button" onClick={remove} aria-label={'Remove ' + o.label}>
        ×
      </button>
    </div>
  )
}
export function Ranking({ poll, selection, select, busy }) {
  const ids = [...selection]
  const find = (id) => poll.options.find((o) => o.id === id)
  const sensors = useSensors(
    useSensor(PointerSensor, { activationConstraint: { distance: 5 } }),
    useSensor(KeyboardSensor, { coordinateGetter: sortableKeyboardCoordinates }),
  )
  function move(i, j) {
    if (!busy && i >= 0 && j >= 0) select(arrayMove(ids, i, j).join(''))
  }
  return (
    <>
      <div className="line">
        <b>
          Your ranking · {ids.length}/{poll.options.length}
        </b>
        <button type="button" className="add" onClick={() => select('')}>
          Reset Ranking
        </button>
      </div>
      <p>Tap in preference order. Drag the handle or use the arrows to reorder.</p>
      <DndContext
        sensors={sensors}
        collisionDetection={closestCenter}
        onDragEnd={({ active, over }) => {
          if (over) move(ids.indexOf(active.id), ids.indexOf(over.id))
        }}
      >
        <SortableContext items={ids} strategy={verticalListSortingStrategy}>
          {ids.map((id, i) => (
            <Row
              key={id}
              o={find(id)}
              index={i}
              last={i === ids.length - 1}
              disabled={busy}
              move={move}
              remove={() => select(selection.replace(id, ''))}
            />
          ))}
        </SortableContext>
      </DndContext>
      <small className="sr8" aria-live="polite">
        {ids.map((id) => find(id).label).join(' → ')}
      </small>
      {ids.length < poll.options.length && <p>Available choices</p>}
      {poll.options
        .filter((o) => !ids.includes(o.id))
        .map((o) => (
          <button
            type="button"
            key={o.id}
            className="pick"
            onClick={() => select(selection + o.id)}
          >
            ＋ {o.label}
          </button>
        ))}
    </>
  )
}

// Animate only the public standings. Draft ballot order stays local.
export function Standings({ poll }) {
  const list = [...poll.options].sort((a, b) => b.count - a.count)
  const ref = useRef(null),
    old = useRef({})
  useLayoutEffect(() => {
    for (const el of ref.current.children) {
      const id = el.dataset.id,
        top = el.offsetTop,
        delta = old.current[id] - top
      if (delta && el.animate && !matchMedia('(prefers-reduced-motion: reduce)').matches)
        el.animate([{ transform: 'translateY(' + delta + 'px)' }, { transform: 'translateY(0)' }], {
          duration: 360,
          easing: 'ease-out',
        })
      old.current[id] = top
    }
  }, [poll])
  return (
    <>
      <div ref={ref} className="board">
        {list.map((o) => (
          <div key={o.id} data-id={o.id} className="rankRow">
            <strong>
              {poll.total ? '#' + (list.findIndex((x) => x.count === o.count) + 1) : '–'}
            </strong>
            <span>{o.label}</span>
            <b>{o.count} pts</b>
          </div>
        ))}
      </div>
      <details>
        <summary>How are scores calculated?</summary>First place earns {list.length} points, second
        earns {list.length - 1}, down to 1 for last place. Equal scores share a rank.
      </details>
    </>
  )
}
