<script>
  // The control stays native. Spread the supplied attributes onto it so its
  // visible label, hint and error remain associated for assistive technology.
  let { label, hint = '', error = '', required = false, children } = $props()
  const id = $props.id()
  const attributes = $derived({id, 'aria-describedby': hint || error ? `${id}-message` : undefined, 'aria-invalid': error ? 'true' : undefined})
</script>
<div class="ui-field">
  <label for={id}>{label}{#if required}<span aria-hidden="true"> *</span>{/if}</label>
  {@render children(attributes)}
  {#if error || hint}<p id={`${id}-message`} class:error role={error ? 'alert' : undefined}>{error || hint}</p>{/if}
</div>
<style>
 .ui-field { margin-bottom:var(--space-4); }
 label { display:block; margin-bottom:var(--space-1); font-size:var(--font-size-secondary,12px); color:var(--muted); }
 p { margin:var(--space-1) 0 0; color:var(--muted); font-size:var(--font-size-secondary,12px); }
 .error { color:var(--danger); }
</style>
