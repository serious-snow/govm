_govm_complete() {
    local current line candidate
    local -a request
    COMPREPLY=()
    current="${COMP_WORDS[COMP_CWORD]}"
    request=("${COMP_WORDS[@]:1:COMP_CWORD-1}")
    if [[ "$current" == -* ]]; then
        request+=("$current")
    fi
    while IFS= read -r line; do
        candidate="${line%%:*}"
        if [[ -n "$candidate" && "$candidate" == "$current"* ]]; then
            COMPREPLY+=("$candidate")
        fi
    done < <("${COMP_WORDS[0]}" "${request[@]}" --generate-shell-completion 2>/dev/null)
}

complete -o default -F _govm_complete govm
