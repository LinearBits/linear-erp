"""Hub pages, wired into navigation by :mod:`linearml_erp.ui.app`.

Each module exposes a ``render()`` function (no top-level Streamlit calls) so the
package imports cleanly and the pages are ordered explicitly via
``st.navigation`` instead of relying on digit-prefixed filenames.
"""
