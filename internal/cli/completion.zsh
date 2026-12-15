# Load after compinit with source <(runs completion zsh)
_runs() {
    local -a previous candidates
    previous=("${(@Q)words[2,CURRENT-1]}")
    if (( ${previous[(I)--]} )); then
        return 0
    fi
    case $previous[-1] in
        --root|--java-home) _files -/; return ;;
    esac
    candidates=("${(@f)$(command runs __complete "${previous[@]}" "${(Q)PREFIX}")}")
    if [[ -n $candidates[1] ]]; then
        compadd -- "${candidates[@]}"
    fi
}
compdef _runs runs
