// Small client-side helpers. Most interactivity is HTMX (server partials)
// and Alpine.js (local UI state).

// Alpine component for the weekly timesheet form: live total of the 7 days.
window.timesheetForm = function () {
  return {
    total: 0,
    recalc() {
      let sum = 0;
      this.$root.querySelectorAll('input[name^="hours_"]').forEach((el) => {
        const v = parseFloat(el.value);
        if (!Number.isNaN(v)) sum += v;
      });
      this.total = Math.round(sum * 100) / 100;
    },
  };
};

document.addEventListener('htmx:responseError', (evt) => {
  const status = evt.detail.xhr.status;
  if (status === 401) {
    window.location.href = '/login';
    return;
  }
  alert('The request failed (' + status + '). Please reload the page and try again.');
});

// Clear the modal container when a modal is dismissed with Escape.
document.addEventListener('keydown', (evt) => {
  if (evt.key === 'Escape') {
    const modal = document.getElementById('modal');
    if (modal && modal.children.length) modal.innerHTML = '';
  }
});
