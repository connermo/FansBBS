<script>
  import { tr } from '../lib/i18n.svelte.js'
  // A table of records for the admin pages: a header, one row per record,
  // the states of a list being loaded, and a footer to load more.
  //
  // columns are { key, label, width?, align? }; cell renders a record's
  // cell for a column, actions the buttons at the end of its row.
  let {
    label,
    columns,
    rows,
    key = (row) => row.id,
    cell,
    actions = null,
    loading = false,
    error = null,
    empty = tr('没有记录。'),
    more = false,
    onmore = null,
    onretry = null,
    rowClass = () => '',
  } = $props()
</script>

<div class="wrap">
  <table aria-label={label} aria-busy={loading}>
    <thead>
      <tr>
        {#each columns as col (col.key)}
          <th scope="col" style:width={col.width} class:right={col.align === 'right'}>{col.label}</th>
        {/each}
        {#if actions}<th scope="col" class="actions"><span class="sr">{tr('操作')}</span></th>{/if}
      </tr>
    </thead>
    <tbody>
      {#each rows as row (key(row))}
        <tr class={rowClass(row)}>
          {#each columns as col (col.key)}
            <td class:right={col.align === 'right'} data-label={col.label}>{@render cell(row, col.key)}</td>
          {/each}
          {#if actions}<td class="actions"><div class="acts">{@render actions(row)}</div></td>{/if}
        </tr>
      {/each}
    </tbody>
  </table>
  {#if loading}
    <p class="state" aria-busy="true">{tr('加载中…')}</p>
  {:else if error}
    <p class="state">{error.message}{#if onretry}<button class="btn small" onclick={onretry}>{tr('重试')}</button>{/if}</p>
  {:else if rows.length === 0}
    <p class="state">{empty}</p>
  {:else if more && onmore}
    <div class="foot"><button class="btn small" onclick={onmore}>{tr('加载更多')}</button></div>
  {/if}
</div>

<style>
  .wrap {
    overflow-x: auto;
    border: 1px solid var(--border);
    border-radius: var(--radius);
    background: var(--surface);
  }

  table {
    width: 100%;
    border-collapse: collapse;
    font-size: var(--font-size-secondary, 13px);
  }

  th {
    position: sticky;
    top: 0;
    padding: 10px 12px;
    border-bottom: 1px solid var(--border);
    background: var(--bg);
    color: var(--muted);
    font-size: var(--font-size-caption, 11px);
    font-weight: 600;
    text-align: left;
    white-space: nowrap;
  }

  td {
    padding: 10px 12px;
    border-bottom: 1px solid var(--border);
    vertical-align: middle;
  }

  tbody tr:last-child td {
    border-bottom: 0;
  }

  tbody tr:hover {
    background: var(--subtle);
  }

  tr.inactive td {
    color: var(--muted);
  }

  .right {
    text-align: right;
  }

  .actions {
    width: 1%;
    text-align: right;
    white-space: nowrap;
  }

  .acts {
    display: inline-flex;
    align-items: center;
    gap: 2px;
  }

  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }

  .state {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 8px;
    padding: 28px 16px;
    color: var(--muted);
    font-size: var(--font-size-secondary, 13px);
  }

  .foot {
    display: flex;
    justify-content: center;
    padding: 10px;
    border-top: 1px solid var(--border);
  }

  /* On a phone each record is a card of label and value lines. */
  @media (max-width: 767px) {
    thead {
      display: none;
    }

    table,
    tbody,
    tr,
    td {
      display: block;
    }

    tr {
      padding: 8px 0;
      border-bottom: 1px solid var(--border);
    }

    td {
      display: flex;
      gap: 12px;
      padding: 4px 12px;
      border: 0;
    }

    td::before {
      flex: none;
      width: 72px;
      color: var(--muted);
      font-size: var(--font-size-caption, 11px);
      content: attr(data-label);
    }

    td.actions {
      justify-content: flex-start;
      width: auto;
      padding-top: 8px;
    }

    td.actions::before {
      content: none;
    }
  }
</style>
