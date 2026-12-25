#!/usr/bin/perl
# httpd.pl <dir> <port> — serves the files of <dir>, as the release page would.
# Perl because it comes with git on every supported system. `ai-specs upgrade`
# downloads over http only.
use strict;
use warnings;
use IO::Socket::INET;

my ( $dir, $port ) = @ARGV;
my $server = IO::Socket::INET->new( LocalAddr => '127.0.0.1', LocalPort => $port, Listen => 5, ReuseAddr => 1 )
  or die "listen on $port: $!";
$SIG{CHLD} = 'IGNORE';
while ( my $client = $server->accept ) {
    if ( fork // 0 ) { close $client; next }
    my ($path) = ( <$client> // '' ) =~ m{^GET /([\w.-]+) };
    while ( my $line = <$client> ) { last if $line =~ /^\r?\n$/ }
    if ( defined $path && open my $file, '<:raw', "$dir/$path" ) {
        local $/;
        my $body = <$file>;
        print $client "HTTP/1.0 200 OK\r\nContent-Length: " . length($body) . "\r\n\r\n", $body;
    }
    else {
        print $client "HTTP/1.0 404 Not Found\r\nContent-Length: 0\r\n\r\n";
    }
    exit 0;
}
