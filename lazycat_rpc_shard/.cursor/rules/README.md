# Cursor Rules for Sui RPC Shard

This directory contains Cursor AI rules that help with codebase navigation and understanding.

## Rule Files

### 00-project-overview.mdc
**Always Applied**: Yes  
**Purpose**: Core project overview and architecture  
**Contains**:
- Project description and goals
- Key components and their locations
- Technology stack
- Current project status
- Documentation references

### 01-coding-standards.mdc
**Applies To**: `*.go`  
**Purpose**: Go coding standards and best practices  
**Contains**:
- Code style guidelines
- Framework requirements (Fiber, GORM)
- Error handling patterns
- Concurrency patterns
- Testing requirements
- Naming conventions

### 02-hex-prefix-sharding.mdc
**Manual Application**: Yes  
**Purpose**: Hex-prefix sharding system explanation  
**Contains**:
- Sharding concept and algorithm
- Prefix extraction methods
- Routing logic
- Shard distribution
- NATS subject schema
- Query routing strategies

### 03-dto-structures.mdc
**Applies To**: `dto/*.go`  
**Purpose**: DTO structure patterns and Sui object models  
**Contains**:
- SuiObject and ObjectData structures
- Owner types and constructors
- RPC request/response DTOs
- Pagination patterns
- Validation methods

### 04-storage-layer.mdc
**Applies To**: `node_services/*.go`  
**Purpose**: Storage layer patterns with PebbleDB  
**Contains**:
- PebbleService lifecycle and operations
- TypeIndexService usage
- Configuration options
- Performance characteristics
- Error handling
- Thread safety patterns

### 05-service-patterns.mdc
**Applies To**: `services/*.go`  
**Purpose**: Service implementation patterns  
**Contains**:
- Service interface pattern
- Key services overview
- Service dependencies
- Error handling patterns
- Response patterns

### 06-testing-standards.mdc
**Applies To**: `*_test.go`, `*_bench_test.go`  
**Purpose**: Testing and benchmarking standards  
**Contains**:
- Test file organization
- Unit test patterns
- Table-driven tests
- Benchmark patterns
- Coverage targets
- Running tests

### 07-nats-integration.mdc
**Manual Application**: Yes  
**Purpose**: NATS JetStream integration patterns  
**Contains**:
- NATS client usage
- Subject schema
- Stream configuration
- Consumer patterns
- Health checking
- Error handling

### 08-configuration.mdc
**Manual Application**: Yes  
**Purpose**: Configuration and environment variables  
**Contains**:
- Configuration files
- Environment variables
- Loading configuration
- Environment-specific configs
- Validation
- Setup scripts

### 09-common-tasks.mdc
**Manual Application**: Yes  
**Purpose**: Common development tasks and workflows  
**Contains**:
- Building
- Testing
- Development mode
- Code quality
- Database operations
- Health checks
- Adding new features
- Debugging

### 10-performance-optimization.mdc
**Manual Application**: Yes  
**Purpose**: Performance optimization guidelines  
**Contains**:
- Performance targets
- Optimization patterns
- Profiling techniques
- Memory optimization
- Concurrency optimization
- Storage tuning
- Query optimization
- Monitoring

## How to Use

### Automatic Rules
Rules marked "Always Applied" or with glob patterns are automatically applied when working on relevant files.

### Manual Rules
To apply a manual rule, use the Cursor command palette or reference it in your prompt:
```
@02-hex-prefix-sharding How does routing work?
```

### File References
Rules use the format `[filename.ext](mdc:filename.ext)` to reference files. Cursor will understand these references and can navigate to the files.

## Rule Maintenance

### Adding New Rules
1. Create a new `.mdc` file with a numbered prefix
2. Add frontmatter with metadata:
   ```markdown
   ---
   alwaysApply: true  # or false
   globs: *.go        # optional
   description: ...   # optional
   ---
   ```
3. Write the rule content in Markdown
4. Update this README

### Updating Rules
- Keep rules concise and focused
- Update when architecture changes
- Reference actual file paths
- Include code examples
- Link to related documentation

## Rule Coverage

| Area | Rule File | Status |
|------|-----------|--------|
| Project Overview | 00-project-overview.mdc | ✅ Complete |
| Coding Standards | 01-coding-standards.mdc | ✅ Complete |
| Sharding System | 02-hex-prefix-sharding.mdc | ✅ Complete |
| DTOs | 03-dto-structures.mdc | ✅ Complete |
| Storage | 04-storage-layer.mdc | ✅ Complete |
| Services | 05-service-patterns.mdc | ✅ Complete |
| Testing | 06-testing-standards.mdc | ✅ Complete |
| NATS | 07-nats-integration.mdc | ✅ Complete |
| Configuration | 08-configuration.mdc | ✅ Complete |
| Common Tasks | 09-common-tasks.mdc | ✅ Complete |
| Performance | 10-performance-optimization.mdc | ✅ Complete |

## Quick Reference

### For New Developers
Start with:
1. `00-project-overview.mdc` - Understand the project
2. `01-coding-standards.mdc` - Learn coding style
3. `09-common-tasks.mdc` - Get started with development

### For Code Review
Reference:
1. `01-coding-standards.mdc` - Style guidelines
2. `06-testing-standards.mdc` - Test requirements
3. `10-performance-optimization.mdc` - Performance checks

### For Architecture Questions
Reference:
1. `00-project-overview.mdc` - High-level architecture
2. `02-hex-prefix-sharding.mdc` - Sharding details
3. `05-service-patterns.mdc` - Service patterns

### For Implementation
Reference:
1. `03-dto-structures.mdc` - Data models
2. `04-storage-layer.mdc` - Storage patterns
3. `07-nats-integration.mdc` - NATS usage

## Related Documentation

- [README.md](../README.md) - Project overview
- [SUI_ARCHITECTURE_V2.md](../SUI_ARCHITECTURE_V2.md) - Complete architecture
- [TASK_CHECKLIST.md](../TASK_CHECKLIST.md) - Progress tracking
- [BENCHMARK_SUMMARY.md](../BENCHMARK_SUMMARY.md) - Performance metrics
- [CONFIG.md](../CONFIG.md) - Configuration guide

---

**Last Updated**: October 29, 2025  
**Total Rules**: 10  
**Status**: Complete

